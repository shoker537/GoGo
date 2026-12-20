package dev.gogo.ide;

import com.goide.psi.*;
import com.goide.psi.impl.GoTypeUtil;
import com.intellij.psi.PsiElement;
import com.intellij.psi.ResolveState;
import dev.gogo.ide.Extension.Family;

import java.util.List;

record Receivers(Family family, GoType type, Receivers element) {
    private static final Receivers STRING = new Receivers(Family.STRING, null);

    private Receivers(Family family, GoType type) {
        this(family, type, null);
    }

    private Receivers sliceElement(PsiElement site) {
        if (family != Family.SLICE) return null;
        if (element != null) return element;
        return type != null && type.getUnderlyingType(site) instanceof GoArrayOrSliceType slice
                ? typed(slice.getType(), site) : null;
    }

    // Limit recovery through incomplete PSI and circular initializers.
    private static final int MAX_DEPTH = 32;

    static Receivers of(GoExpression expression) {
        return infer(expression, MAX_DEPTH);
    }

    private static Receivers typed(GoType type, PsiElement site) {
        if (type == null) return null;
        GoType underlying = type.getUnderlyingType(site);
        if (underlying instanceof GoMapType) return new Receivers(Family.MAP, type);
        if (GoTypeUtil.isSlice(type, site)) return new Receivers(Family.SLICE, type);
        if (GoTypeUtil.isString(type, site) || underlying != null && GoTypeUtil.isString(underlying, site)) {
            return new Receivers(Family.STRING, type);
        }
        if (GoTypeUtil.isNumericType(type, site)) return new Receivers(Family.NUMBER, type);
        return null;
    }

    private static Receivers infer(GoExpression expression, int depth) {
        if (expression == null || depth <= 0) return null;
        var expr = expression.unwrapParentheses();
        var resolved = expr instanceof GoReferenceExpression ref ? ref.resolve() : null;
        if (resolved instanceof GoTypeSpec || resolved instanceof GoImportSpec) return null;
        var known = typed(expr.getGoType(ResolveState.initial()), expr);
        if (known != null) return known;
        if (expr instanceof GoStringLiteral) return STRING;
        if (expr instanceof GoIndexOrSliceExpr index) {
            var source = infer(index.getExpression(), depth - 1);
            if (source == null) return null;
            if (index.isIndexExpression()) return source.sliceElement(index);
            return source.family == Family.SLICE || source.family == Family.STRING ? source : null;
        }
        if (resolved instanceof GoVarOrConstDefinition def) {
            // GoLand cannot infer the element type of a GoGo split() call.
            // Only the second range variable represents a slice element.
            if (def.getParent() instanceof GoRangeClause range) {
                var source = infer(range.getRangeExpression(), depth - 1);
                if (source == null || source.family != Family.SLICE) return null;
                return switch (range.getVarDefinitionList().indexOf(def)) {
                    case 0 -> new Receivers(Family.NUMBER, null);
                    case 1 -> source.sliceElement(range);
                    default -> null;
                };
            }
            var init = def.findExpression();
            if (def.getParent() instanceof GoVarSpec decl && decl.getExpressionList().size() == 1
                    && decl.getExpressionList().getFirst() instanceof GoCallExpr call
                    && (GoGoCalls.isTry(call) || decl.getVarDefinitionList().size() == 2)) {
                int index = decl.getVarDefinitionList().indexOf(def);
                boolean wrapped = GoGoCalls.isTry(call);
                var input = wrapped ? GoGoCalls.tryInput(call) : call;
                if (index < 0 || input == null) return null;
                var conversion = method(input, depth - 1);
                if (!wrapped && index == 0 && conversion != null && conversion.result().equals("(E, bool)")
                        && input.getExpression() instanceof GoReferenceExpression ref
                        && ref.getQualifier() instanceof GoExpression receiver) {
                    var source = infer(receiver, depth - 1);
                    return source == null ? null : source.sliceElement(input);
                }
                if (index == 0 && conversion != null && conversion.name().equals("toInt")) {
                    return new Receivers(Family.NUMBER, null);
                }
                if (!wrapped) return null;
                var outputs = GoGoCalls.outputs(input);
                return index < outputs.size() - 1 && GoGoCalls.returnsError(outputs, input)
                        ? typed(outputs.get(index), expr) : null;
            }
            if (def.getParent() instanceof GoVarSpec spec && spec.getType() != null) return null;
            if (init != null) return infer(init, depth - 1);
        }
        if (!(expr instanceof GoCallExpr call)) return null;
        var helper = ResultHelper.of(call);
        if (helper != null) {
            var input = helper.input(call);
            if (input == null) return null;
            var conversion = method(input, depth - 1);
            if (conversion != null && conversion.name().equals("toInt")) return new Receivers(Family.NUMBER, null);
            var outputs = GoGoCalls.outputs(input);
            return outputs.size() == 2 && GoGoCalls.returnsError(outputs, input) ? typed(outputs.getFirst(), expr) : null;
        }
        if (!(call.getExpression() instanceof GoReferenceExpression ref)
                || !(ref.getQualifier() instanceof GoExpression receiver) || ref.resolve() != null) return null;
        var base = infer(receiver, depth - 1);
        if (base == null) return null;
        var method = base.find(ref.getIdentifier().getText());
        if (method == null || !method.accepts(call.getArgumentList())) return null;
        return switch (method.result()) {
            case "S", "M" -> base;
            case "int" -> new Receivers(Family.NUMBER, null);
            case "string" -> STRING;
            case "[]string" -> new Receivers(Family.SLICE, null, STRING);
            case "[]E" -> new Receivers(Family.SLICE, null, base.sliceElement(call));
            case "[]R" -> new Receivers(Family.SLICE, null);
            case "map[K][]E" -> new Receivers(Family.MAP, null);
            default -> null;
        };
    }

    private Extension find(String name) {
        for (var item : Extension.ALL) {
            if (item.family() == family && item.name().equals(name)) return item;
        }
        return null;
    }

    static Extension method(GoCallExpr call) {
        return method(call, MAX_DEPTH);
    }

    private static Extension method(GoCallExpr call, int depth) {
        if (!(call.getExpression() instanceof GoReferenceExpression ref)
                || !(ref.getQualifier() instanceof GoExpression expression) || ref.resolve() != null) return null;
        var receiver = infer(expression, depth);
        return receiver == null ? null : receiver.find(ref.getIdentifier().getText());
    }

    List<Extension> suggestions(GoExpression receiver) {
        var nativeMethods = type == null ? List.<GoNamedSignatureOwner>of() : GoTypeUtil.getMethodSet(type, receiver);
        var element = type != null && type.getUnderlyingType(receiver) instanceof GoArrayOrSliceType slice
                ? slice.getType() : null;
        return Extension.ALL.stream()
                .filter(item -> item.family() == family)
                .filter(item -> nativeMethods.stream().noneMatch(m -> item.name().equals(m.getName())))
                .filter(item -> !item.writesBack() || assignable(receiver.unwrapParentheses()))
                .filter(item -> element == null || switch (item.name()) {
                    case "sort", "sorted" -> GoTypeUtil.isOrderedComparable(element, receiver);
                    case "contains", "index", "remove", "distinct" -> GoTypeUtil.isComparable(element, receiver, false);
                    default -> true;
                }).toList();
    }

    static boolean assignable(GoExpression receiver) {
        return receiver instanceof GoReferenceExpression
                || receiver instanceof GoIndexOrSliceExpr index && index.isIndexExpression()
                || receiver instanceof GoUnaryExpr unary && unary.getMul() != null;
    }
}
