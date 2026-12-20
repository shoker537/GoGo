package dev.gogo.ide;

import com.goide.highlighting.GoSyntaxHighlightingColors;
import com.goide.psi.*;
import com.intellij.lang.annotation.AnnotationHolder;
import com.intellij.lang.annotation.Annotator;
import com.intellij.lang.annotation.HighlightSeverity;
import com.intellij.openapi.editor.colors.TextAttributesKey;
import com.intellij.psi.PsiElement;
import org.jetbrains.annotations.NotNull;

public final class GoGoAnnotator implements Annotator {
    @Override
    public void annotate(@NotNull PsiElement element, @NotNull AnnotationHolder holder) {
        if (element instanceof GoFile file) {
            GoGoSyntax.annotate(file, holder);
            return;
        }
        if (element instanceof GoReturnStatement statement) {
            if (!GoGoProject.enabled(element.getContainingFile())) return;
            int missing = GoGoCalls.omitted(statement);
            if (missing > 0) highlight(holder, statement.getReturn(), GoSyntaxHighlightingColors.KEYWORD,
                    "GoGo supplies " + missing + " trailing zero " + (missing == 1 ? "value" : "values"));
            return;
        }
        if (!(element instanceof GoCallExpr call) || !(call.getExpression() instanceof GoReferenceExpression ref)) return;

        var id = ref.getIdentifier();
        if (!Extension.isCandidate(id.getText()) || !GoGoProject.enabled(call.getContainingFile())) return;
        var helper = ResultHelper.of(call);
        if (helper != null) {
            highlight(holder, id, GoSyntaxHighlightingColors.BUILTIN_FUNCTION_CALL, "GoGo · " + helper.hint);
            if (call.getArgumentList().getRparen() != null && helper.input(call) == null) {
                error(holder, id, "Expected " + helper.name() + "(" + helper.parameters + ")");
            }
            return;
        }
        if (GoGoCalls.isTry(call)) {
            highlight(holder, id, GoSyntaxHighlightingColors.BUILTIN_FUNCTION_CALL,
                    "GoGo · Return the error and zero values on failure");
            if (call.getArgumentList().getRparen() != null) {
                String problem = GoGoCalls.tryProblem(call);
                if (problem != null) error(holder, id, problem);
            }
            return;
        }
        var method = Receivers.method(call);
        if (method == null) return;
        String signature = method.name() + "(" + method.parameters() + ") " + method.result();
        highlight(holder, id, GoSyntaxHighlightingColors.LOCAL_FUNCTION_CALL,
                "GoGo · " + signature + " → " + method.hint());
        if (call.getArgumentList().getRparen() == null) return;
        if (!method.accepts(call.getArgumentList())) {
            error(holder, id, "Expected " + signature.trim());
        } else if (method.name().equals("put") && !GoGoCalls.standalone(call)) {
            error(holder, id, "put must be a standalone statement");
        } else if (method.writesBack()) {
            if (!GoGoCalls.standalone(call)) {
                error(holder, id, method.name() + " must be a standalone statement");
            } else if (!(ref.getQualifier() instanceof GoExpression receiver)
                    || !Receivers.assignable(receiver.unwrapParentheses())) {
                error(holder, id, method.name() + " requires an assignable slice receiver");
            }
        }
    }

    private static void highlight(AnnotationHolder holder, PsiElement token, TextAttributesKey color, String hint) {
        holder.newSilentAnnotation(HighlightSeverity.INFORMATION).range(token)
                .textAttributes(color).tooltip(hint).create();
    }

    private static void error(AnnotationHolder holder, PsiElement token, String message) {
        holder.newAnnotation(HighlightSeverity.ERROR, message).range(token).create();
    }
}
