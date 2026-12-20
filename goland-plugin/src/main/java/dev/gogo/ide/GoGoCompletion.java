package dev.gogo.ide;

import com.goide.psi.*;
import com.intellij.codeInsight.completion.*;
import com.intellij.codeInsight.completion.util.ParenthesesInsertHandler;
import com.intellij.codeInsight.lookup.LookupElementBuilder;
import com.intellij.icons.AllIcons;
import com.intellij.psi.util.PsiTreeUtil;
import org.jetbrains.annotations.NotNull;

public final class GoGoCompletion extends CompletionContributor {
    @Override
    public void fillCompletionVariants(@NotNull CompletionParameters parameters, @NotNull CompletionResultSet result) {
        if (parameters.getCompletionType() != CompletionType.BASIC
                || !GoGoProject.enabled(parameters.getOriginalFile())) return;
        var position = parameters.getPosition();
        var ref = PsiTreeUtil.getParentOfType(position, GoReferenceExpression.class);
        if (ref == null || ref.getIdentifier() != position) return;
        if (ref.getQualifier() instanceof GoExpression expr) {
            var receiver = Receivers.of(expr);
            if (receiver == null) return;
            for (var item : receiver.suggestions(expr)) {
                String type = item.result();
                if (item.name().equals("clone") && receiver.type() != null) {
                    type = receiver.type().getPresentationText();
                }
                result.addElement(LookupElementBuilder.create(item.name())
                        .withIcon(AllIcons.Nodes.Method)
                        .withTailText("(" + item.parameters() + ")  ·  GoGo", true)
                        .withTypeText(type, true)
                        .withInsertHandler(ParenthesesInsertHandler.getInstance(!item.parameters().isEmpty())));
            }
        } else if (ref.getRawQualifier() == null && parameters.getOriginalFile() instanceof GoFile file) {
            for (var helper : ResultHelper.values()) {
                if (!available(file, helper.name())) continue;
                result.addElement(LookupElementBuilder.create(helper.name())
                        .withIcon(AllIcons.Nodes.Function)
                        .withTailText("(" + helper.parameters + ")  ·  GoGo", true)
                        .withTypeText("T", true)
                        .withInsertHandler(ParenthesesInsertHandler.WITH_PARAMETERS));
            }
            if (!GoGoCalls.canTry(ref) || !available(file, "Try")) return;
            result.addElement(LookupElementBuilder.create("Try")
                    .withIcon(AllIcons.Nodes.Function)
                    .withTailText("(call)  ·  GoGo", true)
                    .withTypeText("propagate error", true)
                    .withInsertHandler(ParenthesesInsertHandler.WITH_PARAMETERS));
        }
    }

    private static boolean available(GoFile file, String name) {
        return file.getFunctions(name).isEmpty() && file.getVars(name).isEmpty()
                && file.getTypes(name).isEmpty() && file.getConstants(name).isEmpty();
    }
}
