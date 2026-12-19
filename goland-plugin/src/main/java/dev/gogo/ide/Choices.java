package dev.gogo.ide;

import com.intellij.openapi.util.TextRange;
import com.intellij.psi.tree.TokenSet;
import dev.gogo.ide.SingleIfs.Token;
import lombok.experimental.UtilityClass;

import java.util.ArrayList;
import java.util.List;

import static com.goide.GoTypes.*;

@UtilityClass
class Choices {
    private static final TokenSet OPEN = TokenSet.create(LPAREN, LBRACK, LBRACE);
    private static final TokenSet CLOSE = TokenSet.create(RPAREN, RBRACK, RBRACE);
    private static final TokenSet STOP = TokenSet.create(COMMA, SEMICOLON, SEMICOLON_SYNTHETIC,
            ASSIGN, VAR_ASSIGN, RETURN, CASE, VAR, CONST);
    record Choice(int question, int colon, TextRange range, String hint) {}

    // Replace separators with single-character binary operators in the
    // syntax-only PSI copy. No operand text or editor offset changes.
    static List<Choice> normalize(List<Token> tokens, StringBuilder copy) {
        var choices = new ArrayList<Choice>();
        for (int q = tokens.size() - 2; q > 0; q--) {
            if (!question(tokens.get(q), copy)) continue;
            int first = q;
            int depth = 0;
            while (first > 0) {
                var token = tokens.get(first - 1);
                var kind = token.kind();
                if (CLOSE.contains(kind)) depth++;
                if (depth == 0 && (OPEN.contains(kind) || STOP.contains(kind)
                        || kind == COLON || question(token, copy))) break;
                if (OPEN.contains(kind)) depth--;
                first--;
            }
            int colon = -1;
            int last = q + 1;
            depth = 0;
            for (; last < tokens.size(); last++) {
                var token = tokens.get(last);
                var kind = token.kind();
                if (depth == 0) {
                    if (CLOSE.contains(kind) || STOP.contains(kind)) break;
                    if (kind == COLON && copy.charAt(token.start()) == ':') {
                        if (colon >= 0) break;
                        colon = last;
                    }
                }
                if (OPEN.contains(kind)) depth++;
                if (CLOSE.contains(kind)) depth--;
            }
            if (first == q || colon < 0 || last <= colon + 1) continue;
            int question = tokens.get(q).start();
            int separator = tokens.get(colon).start();
            boolean fallback = colon == q + 1;
            copy.setCharAt(question, '+');
            copy.setCharAt(separator, fallback ? ' ' : '+');
            var range = new TextRange(tokens.get(first).start(), tokens.get(last - 1).end());
            choices.add(new Choice(question, separator, range,
                    fallback ? "GoGo · Dereference or use fallback on nil" : "GoGo · Conditional expression"));
        }
        return choices;
    }

    private static boolean question(Token token, CharSequence source) {
        return token.end() == token.start() + 1 && source.charAt(token.start()) == '?';
    }
}
