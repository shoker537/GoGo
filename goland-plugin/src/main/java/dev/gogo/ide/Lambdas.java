package dev.gogo.ide;

import com.intellij.openapi.util.TextRange;
import com.intellij.psi.tree.TokenSet;
import dev.gogo.ide.SingleIfs.Token;
import lombok.experimental.UtilityClass;

import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Set;

import static com.goide.GoTypes.*;

@UtilityClass
class Lambdas {
    private static final TokenSet OPEN = TokenSet.create(LPAREN, LBRACK, LBRACE);
    private static final TokenSet CLOSE = TokenSet.create(RPAREN, RBRACK, RBRACE);

    record Lambda(int arrow, TextRange range, Set<String> names) {}

    // Keep the expression in the syntax-only copy and blank out its header.
    // The nearest enclosing delimiter distinguishes arguments from case lists.
    static List<Lambda> normalize(List<Token> tokens, StringBuilder copy) {
        var result = new ArrayList<Lambda>();
        var stack = new ArrayDeque<Integer>();
        int lastOpen = -1;
        for (int i = 0; i + 2 < tokens.size(); i++) {
            var token = tokens.get(i);
            if (OPEN.contains(token.kind())) stack.push(i);
            if (CLOSE.contains(token.kind())) lastOpen = stack.isEmpty() ? -1 : stack.pop();
            if (token.kind() != MINUS || i == 0 || stack.isEmpty()
                    || tokens.get(stack.peek()).kind() != LPAREN
                    || copy.charAt(token.end()) != '>') continue;
            boolean group = tokens.get(i - 1).kind() == RPAREN;
            int first = group ? lastOpen : i - 1;
            if (first < 1 || (group && tokens.get(first).kind() != LPAREN)) continue;
            if (first - 1 != stack.peek() && tokens.get(first - 1).kind() != COMMA) continue;
            var names = parameters(tokens, copy, group ? first + 1 : first, group ? i - 1 : i);
            if (names == null) continue;
            int end = bodyEnd(tokens, i + 2);
            if (end <= i + 2) continue;
            int start = tokens.get(first).start();
            var range = new TextRange(start, tokens.get(end - 1).end());
            result.add(new Lambda(token.start(), range, names));
            for (int j = start; j < token.end() + 1; j++) copy.setCharAt(j, ' ');
        }
        return result;
    }

    private static Set<String> parameters(List<Token> tokens, StringBuilder copy, int first, int end) {
        var names = new HashSet<String>();
        for (int j = first; j < end; j += 2) {
            var id = tokens.get(j);
            if (id.kind() != IDENTIFIER || j + 1 < end && tokens.get(j + 1).kind() != COMMA) return null;
            String name = copy.substring(id.start(), id.end());
            if (!name.equals("_") && !names.add(name)) return null;
        }
        return Set.copyOf(names);
    }

    private static int bodyEnd(List<Token> tokens, int first) {
        int depth = 0;
        for (int i = first; i < tokens.size(); i++) {
            var kind = tokens.get(i).kind();
            if (depth == 0 && (kind == COMMA || kind == RPAREN)) return i;
            if (OPEN.contains(kind)) depth++;
            if (CLOSE.contains(kind) && --depth < 0) break;
        }
        return -1;
    }
}
