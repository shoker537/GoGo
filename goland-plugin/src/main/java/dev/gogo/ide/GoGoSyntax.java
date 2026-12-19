package dev.gogo.ide;

import com.goide.GoTypes;
import com.goide.highlighting.GoSyntaxHighlightingColors;
import com.goide.psi.GoCaseClause;
import com.goide.psi.GoCommClause;
import com.goide.psi.GoFile;
import com.goide.psi.GoSwitchStatement;
import com.intellij.codeInsight.highlighting.HighlightErrorFilter;
import com.intellij.lang.annotation.AnnotationHolder;
import com.intellij.lang.annotation.HighlightSeverity;
import com.intellij.openapi.util.TextRange;
import com.intellij.psi.PsiErrorElement;
import com.intellij.psi.PsiFile;
import com.intellij.psi.PsiFileFactory;
import com.intellij.psi.util.CachedValueProvider;
import com.intellij.psi.util.CachedValuesManager;
import com.intellij.psi.util.PsiTreeUtil;
import org.jetbrains.annotations.NotNull;

import java.util.ArrayList;
import java.util.List;
import java.util.TreeMap;

public final class GoGoSyntax extends HighlightErrorFilter {
    private record Mark(int offset, TextRange statement, SingleIfs.Body body, String hint, int width,
                        Lambdas.Lambda lambda) {
        Mark(int offset, TextRange statement, SingleIfs.Body body, String hint, int width) {
            this(offset, statement, body, hint, width, null);
        }
    }

    static boolean lambdaParameter(GoFile file, int offset, String name) {
        for (var mark : marks(file)) {
            if (mark.lambda() != null && mark.statement().containsOffset(offset)
                    && mark.lambda().names().contains(name)) return true;
        }
        return false;
    }

    static SingleIfs.Body singleIfAt(GoFile file, int start, int end) {
        for (var mark : marks(file)) {
            if (mark.body() != null && mark.statement().getStartOffset() <= start
                    && end <= mark.statement().getEndOffset()) return mark.body();
        }
        return null;
    }

    static void annotate(GoFile file, AnnotationHolder holder) {
        for (var mark : marks(file)) {
            holder.newSilentAnnotation(HighlightSeverity.INFORMATION)
                    .range(TextRange.from(mark.offset(), mark.width()))
                    .textAttributes(mark.body() == null ? GoSyntaxHighlightingColors.OPERATOR : GoSyntaxHighlightingColors.KEYWORD)
                    .tooltip(mark.hint()).create();
        }
    }

    @Override
    public boolean shouldHighlightErrorElement(@NotNull PsiErrorElement error) {
        if (!(error.getContainingFile() instanceof GoFile file)) return true;
        for (var mark : marks(file)) {
            if (mark.statement().contains(error.getTextRange())) return false;
        }
        return true;
    }

    private static List<Mark> marks(GoFile file) {
        return syntax(file).marks();
    }

    private record Syntax(List<Mark> marks, PsiFile parsed, TreeMap<Integer, Character> braces) {
        static final Syntax EMPTY = new Syntax(List.of(), null, new TreeMap<>());
    }

    static boolean reachableAfterReturn(GoFile file, int start, int end) {
        var syntax = syntax(file);
        if (syntax.parsed() == null || syntax.braces().isEmpty()) return false;
        var braces = syntax.braces();
        int from = start + braces.headMap(start, true).size();
        int to = end + braces.headMap(end, false).size();
        if (from >= to) return false;
        var owner = ReturnFlow.owner(syntax.parsed().findElementAt(from));
        if (owner == null) return false;
        for (var mark : syntax.marks()) {
            if (mark.body() == null || mark.statement().getEndOffset() > start) continue;
            int action = mark.body().range().getStartOffset();
            var token = syntax.parsed().findElementAt(action + braces.headMap(action, true).size());
            if (token != null && token.getNode().getElementType() == GoTypes.RETURN
                    && ReturnFlow.owner(token) == owner) {
                return ReturnFlow.reachable(owner, new TextRange(from, to));
            }
        }
        return false;
    }

    private static Syntax syntax(GoFile file) {
        if (!GoGoProject.enabled(file)) return Syntax.EMPTY;
        return CachedValuesManager.getCachedValue(file,
                () -> CachedValueProvider.Result.create(normalize(file), file));
    }

    // Only suppress syntax recovery errors if the entire normalized copy parses.
    // Work in UTF-16 offsets so IntelliJ ranges still point at the source tokens.
    private static Syntax normalize(GoFile file) {
        String text = file.getText();
        if (!text.contains("->") && !text.contains("if") && !text.contains("?")) return Syntax.EMPTY;
        // GoLand can recover "if (ok) f()" as an initializer and a condition
        // without creating a PsiErrorElement. Its inspections still report errors.
        var tokens = SingleIfs.tokens(text);
        var bodies = SingleIfs.find(tokens);
        var marks = new ArrayList<Mark>();
        var offsets = new ArrayList<Integer>();
        var copy = new StringBuilder(text);
        if (text.contains("?")) {
            for (var choice : Choices.normalize(tokens, copy)) {
                marks.add(new Mark(choice.question(), choice.range(), null, choice.hint(), 1));
                marks.add(new Mark(choice.colon(), choice.range(), null, choice.hint(), 1));
            }
        }
        if (text.contains("->")) {
            for (var lambda : Lambdas.normalize(tokens, copy)) {
                marks.add(new Mark(lambda.arrow(), lambda.range(), null, "GoGo lambda expression", 2, lambda));
            }
            PsiTreeUtil.processElements(file, element -> {
                if (element.getNode().getElementType() == GoTypes.MINUS) {
                    int start = element.getTextRange().getStartOffset();
                    if (text.startsWith("->", start) && copy.charAt(start) == '-') {
                        offsets.add(start);
                        copy.replace(start, start + 2, ": ");
                    }
                }
                return true;
            });
        }
        if (offsets.isEmpty() && bodies.isEmpty() && marks.isEmpty()) return Syntax.EMPTY;
        var braces = new TreeMap<Integer, Character>();
        for (var body : bodies) {
            int end = body.range().getEndOffset();
            braces.put(body.range().getStartOffset(), '{');
            braces.put(end, '}');
            marks.add(new Mark(body.keyword(), new TextRange(body.keyword(), end), body, "GoGo single-statement if", 2));
        }
        braces.descendingMap().forEach((at, brace) -> copy.insert(at.intValue(), brace.charValue()));
        var parsed = PsiFileFactory.getInstance(file.getProject())
                .createFileFromText(file.getName(), file.getLanguage(), copy);
        if (PsiTreeUtil.findChildOfType(parsed, PsiErrorElement.class) != null) return Syntax.EMPTY;
        for (int offset : offsets) {
            var token = parsed.findElementAt(offset + braces.headMap(offset, true).size());
            if (token == null || !(token.getParent() instanceof GoCaseClause clause)
                    || clause instanceof GoCommClause || clause.getColon() != token
                    || clause.getStatementList().isEmpty()) return Syntax.EMPTY;
            var statement = PsiTreeUtil.getParentOfType(clause, GoSwitchStatement.class);
            if (statement == null) return Syntax.EMPTY;
            var range = statement.getTextRange();
            marks.add(new Mark(offset, new TextRange(original(range.getStartOffset(), braces),
                    original(range.getEndOffset(), braces)), null, "GoGo switch case", 2));
        }
        return new Syntax(List.copyOf(marks), parsed, braces);
    }

    private static int original(int position, TreeMap<Integer, Character> braces) {
        for (int inserted : braces.keySet()) {
            if (inserted >= position) break;
            position--;
        }
        return position;
    }
}
