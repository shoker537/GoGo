package dev.gogo.ide;

import com.goide.controlflow.GoControlFlowProvider;
import com.goide.psi.GoFunctionLit;
import com.goide.psi.GoFunctionOrMethodDeclaration;
import com.intellij.codeInsight.controlflow.ControlFlowUtil;
import com.intellij.openapi.util.TextRange;
import com.intellij.psi.PsiElement;
import com.intellij.psi.util.CachedValueProvider;
import com.intellij.psi.util.CachedValuesManager;
import com.intellij.psi.util.PsiTreeUtil;
import lombok.experimental.UtilityClass;

import java.util.HashSet;
import java.util.Set;

@UtilityClass
class ReturnFlow {
    static PsiElement owner(PsiElement token) {
        return PsiTreeUtil.getNonStrictParentOfType(token, GoFunctionOrMethodDeclaration.class, GoFunctionLit.class);
    }

    // Mirror GoUnreachableCodeInspection's walk from the function entry.
    // Only discard diagnostics for exact instructions proven reachable.
    static boolean reachable(PsiElement owner, TextRange range) {
        Set<TextRange> reached = CachedValuesManager.getCachedValue(owner,
                () -> CachedValueProvider.Result.create(walk(owner), owner.getContainingFile()));
        return reached.contains(range);
    }

    private static Set<TextRange> walk(PsiElement owner) {
        var flow = GoControlFlowProvider.INSTANCE.getControlFlow(owner);
        if (flow == null || flow.getInstructions().length == 0) return Set.of();
        var reached = new HashSet<TextRange>();
        ControlFlowUtil.process(flow.getInstructions(), 0, instruction -> {
            var element = instruction.getElement();
            if (element != null) reached.add(element.getTextRange());
            return true;
        });
        return Set.copyOf(reached);
    }
}
