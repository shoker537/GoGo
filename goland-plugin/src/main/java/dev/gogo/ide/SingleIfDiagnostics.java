package dev.gogo.ide;

import com.goide.i18n.GoBundle;
import com.goide.psi.GoFile;
import lombok.experimental.UtilityClass;

import java.util.regex.Pattern;

// The native Go parser can interpret "if (ok) f()" as "if (ok); f() {}".
// Match only the diagnostics on the roles that this recovery gets wrong.
@UtilityClass
class SingleIfDiagnostics {
    private static final String SEPARATOR = GoBundle.message("go.error.annotator.semicolon.is.missing");
    private static final String PARENS = GoBundle.message("go.inspection.problem.redundant.parentheses");
    private static final Pattern UNUSED = template("go.error.annotator.evaluated.but.not.used");
    private static final Pattern VOID_CALL = template("go.error.annotator.call.used.as.value.but.it.returns.nothing");
    private static final Pattern NON_BOOL = template("go.inspection.problem.non.bool.used.as.condition");

    private static Pattern template(String key) {
        String marker = "__GOGO_EXPRESSION__";
        String message = GoBundle.message(key, marker);
        int index = message.indexOf(marker);
        if (index < 0) return Pattern.compile("(?!)");
        return Pattern.compile(Pattern.quote(message.substring(0, index)) + ".+"
                + Pattern.quote(message.substring(index + marker.length())), Pattern.DOTALL);
    }

    static boolean isRecovery(GoFile file, String message, int start, int end) {
        boolean separator = SEPARATOR.equals(message);
        boolean condition = PARENS.equals(message) || UNUSED.matcher(message).matches();
        boolean action = VOID_CALL.matcher(message).matches() || NON_BOOL.matcher(message).matches();
        if (!separator && !condition && !action) return false;

        var body = GoGoSyntax.singleIfAt(file, start, end);
        if (body == null) return false;
        int left = body.condition().getStartOffset();
        int right = body.condition().getEndOffset();
        int first = body.range().getStartOffset();
        if (separator) return start >= right - 1 && start <= first;
        if (condition) return start == left && end <= right;

        // A nested call used as an argument can genuinely return no value.
        // Only the leading callee of the action was mistaken for a condition.
        if (start < first) return false;
        var source = file.getViewProvider().getContents();
        for (int i = first; i < start; i++) {
            char c = source.charAt(i);
            if (c != '.' && !Character.isJavaIdentifierPart(c)) return false;
        }
        return true;
    }
}
