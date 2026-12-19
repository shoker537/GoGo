package dev.gogo.ide;

import com.goide.GoParserDefinition;
import com.goide.lexer.GoLexer;
import com.intellij.openapi.util.TextRange;
import com.intellij.psi.tree.IElementType;
import com.intellij.psi.tree.TokenSet;
import lombok.experimental.UtilityClass;

import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.List;

import static com.goide.GoTypes.*;

@UtilityClass
class SingleIfs {
    private static final TokenSet STARTERS = TokenSet.create(IDENTIFIER, RETURN, BREAK, CONTINUE,
            GOTO, GO, DEFER, VAR, CONST, TYPE);

    record Token(IElementType kind, int start, int end) {}
    record Body(int keyword, TextRange condition, TextRange range) {}

    static List<Token> tokens(String source) {
        var lexer = new GoLexer();
        lexer.start(source);
        var tokens = new ArrayList<Token>();
        while (lexer.getTokenType() != null) {
            var kind = lexer.getTokenType();
            if (kind == SEMICOLON_SYNTHETIC || (!GoParserDefinition.Lazy.WHITESPACES.contains(kind)
                    && !GoParserDefinition.Lazy.COMMENTS.contains(kind))) {
                tokens.add(new Token(kind, lexer.getTokenStart(), lexer.getTokenEnd()));
            }
            lexer.advance();
        }

        return tokens;
    }

    static List<Body> find(List<Token> tokens) {
        var bodies = new ArrayList<Body>();
        var parens = new ArrayDeque<Integer>();
        for (int i = 0; i + 1 < tokens.size(); i++) {
            var kind = tokens.get(i).kind();
            if (kind == LPAREN) parens.push(i);
            if (kind != RPAREN || parens.isEmpty()) continue;
            int open = parens.pop();
            if (open == 0 || tokens.get(open - 1).kind() != IF || !STARTERS.contains(tokens.get(i + 1).kind())) continue;
            int start = tokens.get(i + 1).start();
            int end = bodyEnd(tokens, i + 1);
            var condition = new TextRange(tokens.get(open).start(), tokens.get(i).end());
            bodies.add(new Body(tokens.get(open - 1).start(), condition, new TextRange(start, end)));
        }
        return bodies;
    }

    private static int bodyEnd(List<Token> tokens, int first) {
        int depth = 0;
        int end = tokens.get(first).end();
        for (int i = first; i < tokens.size(); i++) {
            Token token = tokens.get(i);
            var kind = token.kind();
            if (depth == 0 && (kind == SEMICOLON || kind == SEMICOLON_SYNTHETIC || kind == ELSE
                    || kind == RBRACE || kind == RPAREN || kind == RBRACK)) break;
            if (kind == LPAREN || kind == LBRACK || kind == LBRACE) depth++;
            if (kind == RPAREN || kind == RBRACK || kind == RBRACE) depth--;
            end = token.end();
        }
        return end;
    }
}
