package dev.gogo.ide;

import com.goide.i18n.GoBundle;
import com.goide.psi.*;
import com.intellij.codeInsight.daemon.impl.HighlightInfo;
import com.intellij.codeInsight.daemon.impl.HighlightInfoFilter;
import com.intellij.psi.PsiElement;
import com.intellij.psi.PsiFile;
import com.intellij.psi.util.PsiTreeUtil;
import org.jetbrains.annotations.NotNull;

// Fail open for unknown diagnostics. Never hide all errors on a line or block.
public final class GoGoHighlightFilter implements HighlightInfoFilter {
    @Override
    public boolean accept(@NotNull HighlightInfo info, PsiFile file) {
        if (!(file instanceof GoFile go) || info.getDescription() == null) return true;
        String message = info.getDescription();
        int offset = info.getStartOffset();
        if (offset < 0 || offset >= file.getTextLength()) return true;
        if ("GoUnreachableCode".equals(info.getInspectionToolId())
                || message.equals(GoBundle.message("go.inspection.problem.unreachable.code"))) {
            return !GoGoSyntax.reachableAfterReturn(go, offset, info.getEndOffset());
        }
        if (SingleIfDiagnostics.isRecovery(go, message, offset, info.getEndOffset())) return false;
        if (message.equals(GoBundle.message("go.inspection.problem.not.enough.arguments.to.return"))) {
            if (!GoGoProject.enabled(file)) return true;
            var statement = PsiTreeUtil.getParentOfType(file.findElementAt(offset), GoReturnStatement.class);
            return statement == null || GoGoCalls.omitted(statement) == 0;
        }

        PsiElement leaf = file.findElementAt(offset);
        if (leaf == null || !(leaf.getParent() instanceof GoReferenceExpression ref)
                || ref.getIdentifier() != leaf || info.getEndOffset() != leaf.getTextRange().getEndOffset()) return true;

        String name = leaf.getText();
        if (!message.equals(GoBundle.message("go.inspection.unresolved.reference.message", "'" + name + "'"))
                && !message.equals(GoBundle.message("go.inspection.unresolved.reference.message", name))
                && !"GoUnresolvedReference".equals(info.getInspectionToolId())) return true;
        if (!GoGoProject.enabled(file)) return true;
        if (ref.getRawQualifier() == null && GoGoSyntax.lambdaParameter(go, offset, name)) return false;
        if (!Extension.isCandidate(name) || !(ref.getParent() instanceof GoCallExpr call)
                || call.getExpression() != ref) return true;
        return !GoGoCalls.isTry(call) && ResultHelper.of(call) == null && Receivers.method(call) == null;
    }
}
