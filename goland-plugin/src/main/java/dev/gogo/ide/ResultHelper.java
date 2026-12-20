package dev.gogo.ide;

import com.goide.psi.GoCallExpr;
import com.goide.psi.GoReferenceExpression;

enum ResultHelper {
    Must("call", "Panic on error"),
    OrElse("call, fallback T", "Use the supplied value on error"),
    OrElseGet("call, fallback func() T", "Invoke the fallback only on error");

    final String parameters;
    final String hint;

    ResultHelper(String parameters, String hint) {
        this.parameters = parameters;
        this.hint = hint;
    }

    static ResultHelper named(String name) {
        return switch (name) {
            case "Must" -> Must;
            case "OrElse" -> OrElse;
            case "OrElseGet" -> OrElseGet;
            default -> null;
        };
    }

    static ResultHelper of(GoCallExpr call) {
        if (!(call.getExpression() instanceof GoReferenceExpression ref) || ref.getRawQualifier() != null) return null;
        var helper = named(ref.getText());
        return helper != null && ref.resolve() == null ? helper : null;
    }

    GoCallExpr input(GoCallExpr call) {
        var args = call.getArgumentList();
        var values = args.getExpressionList();
        if (args.getTripleDot() != null || values.size() != (this == Must ? 1 : 2)) return null;
        return values.getFirst().unwrapParentheses() instanceof GoCallExpr inner ? inner : null;
    }
}
