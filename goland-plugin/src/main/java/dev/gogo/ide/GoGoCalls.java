package dev.gogo.ide;

import com.goide.GoTypes;
import com.goide.psi.*;
import com.goide.psi.impl.GoTypeUtil;
import com.intellij.psi.PsiElement;
import com.intellij.psi.ResolveState;
import com.intellij.psi.util.PsiTreeUtil;
import lombok.experimental.UtilityClass;

import java.util.List;

@UtilityClass
class GoGoCalls {
    static GoSignatureOwner enclosing(PsiElement site) {
        return PsiTreeUtil.getParentOfType(site, GoSignatureOwner.class);
    }

    static List<GoType> results(GoSignatureOwner owner) {
        return owner == null ? List.of() : GoTypeUtil.getListOfTypesFromTypeList(owner.getResultType());
    }

    static boolean returnsError(List<GoType> types, PsiElement site) {
        if (types.isEmpty()) return false;
        GoType last = types.getLast();
        return GoTypeUtil.isError(last, site) || GoTypeUtil.isError(GoTypeUtil.unwrapAlias(last, site), site);
    }

    static boolean canTry(PsiElement site) {
        return returnsError(results(enclosing(site)), site);
    }

    static boolean isTry(GoCallExpr call) {
        return call.getExpression() instanceof GoReferenceExpression ref
                && ref.getRawQualifier() == null && ref.textMatches("Try") && ref.resolve() == null;
    }

    static GoCallExpr tryInput(GoCallExpr call) {
        var args = call.getArgumentList();
        var values = args.getExpressionList();
        if (args.getTripleDot() != null || values.size() != 1) return null;
        return values.getFirst().unwrapParentheses() instanceof GoCallExpr inner ? inner : null;
    }

    static List<GoType> outputs(GoExpression expr) {
        return GoTypeUtil.getListOfTypesFromTypeList(expr.getGoType(ResolveState.initial()));
    }

    // GoLand 263 wraps even a single expression statement in a left-hand
    // expression list. An assignment also has such a list, but a different owner.
    static boolean standalone(GoCallExpr call) {
        PsiElement parent = call.getParent();
        if (parent instanceof GoLeftHandExprList list) {
            var expressions = list.getExpressionList();
            return expressions.size() == 1 && expressions.getFirst() == call
                    && list.getParent() instanceof GoSimpleStatement simple
                    && simple.getLeftHandExprList() == list;
        }
        if (parent instanceof GoSimpleStatement simple && simple.getExpression() == call) return true;
        return isShortIfAction(call);
    }

    private static boolean isShortIfAction(GoCallExpr call) {
        if (!(call.getParent() instanceof GoIfStatement) || !(call.getContainingFile() instanceof GoFile file)) {
            return false;
        }
        var range = call.getTextRange();
        var body = GoGoSyntax.singleIfAt(file, range.getStartOffset(), range.getEndOffset());
        return body != null && body.range().equals(range);
    }

    // Only the standalone statement forms accepted by the transpiler.
    static int destinations(GoCallExpr call) {
        PsiElement parent = call.getParent();
        int count;
        if (parent instanceof GoShortVarDeclaration decl && decl.getExpressionList().size() == 1) {
            count = decl.getVarDefinitionList().size();
        } else if (parent instanceof GoAssignmentStatement stmt && stmt.getExpressionList().size() == 1
                && stmt.getAssignOp().getAssign() != null && stmt.getLeftHandExprList() != null) {
            var lhs = stmt.getLeftHandExprList().getExpressionList();
            for (var expr : lhs) {
                if (!(expr instanceof GoReferenceExpression ref) || ref.getRawQualifier() != null) return -1;
            }
            count = lhs.size();
        } else if (isShortIfAction(call)) {
            return 0;
        } else if (standalone(call)) {
            if (parent instanceof GoLeftHandExprList) parent = parent.getParent();
            count = 0;
        } else {
            return -1;
        }
        while (parent instanceof GoShortVarDeclaration || parent instanceof GoAssignmentStatement
                || parent instanceof GoSimpleStatement) {
            parent = parent.getParent();
        }
        if (parent instanceof GoStatement statement && statement.getNode().getElementType() == GoTypes.STATEMENT) {
            parent = statement.getParent();
        }
        return parent instanceof GoStatementsHolder ? count : -1;
    }

    static String tryProblem(GoCallExpr call) {
        if (!canTry(call)) return "Try requires a function whose last result is error";
        int count = destinations(call);
        if (count < 0) return "Use Try in a standalone assignment or error-only statement";
        var inner = tryInput(call);
        if (inner == null) return "Try expects exactly one function call";
        var extension = Receivers.method(inner);
        if (extension != null && extension.name().equals("toInt")) {
            return count == 1 ? null : "Try requires one destination for toInt()";
        }
        var types = outputs(inner);
        if (types.isEmpty() && inner.resolveSignature() == null) return null;
        if (!returnsError(types, inner)) return "The last result passed to Try must be error";
        if (types.size() != count + 1) return "Try requires " + (types.size() - 1) + " destination(s)";
        return null;
    }

    static int omitted(GoReturnStatement statement) {
        var owner = enclosing(statement);
        if (owner == null || owner.getResult() == null) return 0;
        var results = results(owner);
        var expressions = statement.getExpressionList();
        if (expressions.size() >= results.size()) return 0;
        if (expressions.isEmpty()) {
            var result = owner.getResult();
            if (result != null && result.getParameters() != null
                    && !result.getParameters().getDefinitionList().isEmpty()) return 0;
        }
        int supplied = expressions.size();
        if (supplied == 1 && expressions.getFirst().unwrapParentheses() instanceof GoCallExpr call) {
            var extension = Receivers.method(call);
            if (extension != null && (extension.name().equals("toInt") || extension.result().equals("(E, bool)"))) {
                return Math.max(0, results.size() - 2);
            }
            var types = outputs(call);
            if (types.isEmpty()) {
                if (extension == null || extension.result().isEmpty()) return 0;
            } else {
                supplied = types.size();
            }
        }
        return Math.max(0, results.size() - supplied);
    }
}
