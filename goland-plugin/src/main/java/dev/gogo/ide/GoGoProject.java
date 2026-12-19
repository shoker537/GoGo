package dev.gogo.ide;

import com.goide.psi.GoFile;
import com.goide.sdk.GoSdkService;
import com.intellij.openapi.module.ModuleUtilCore;
import com.intellij.openapi.project.DumbService;
import com.intellij.openapi.roots.ProjectFileIndex;
import com.intellij.openapi.vfs.VirtualFile;
import com.intellij.psi.PsiFile;
import lombok.experimental.UtilityClass;

@UtilityClass
class GoGoProject {
    static boolean enabled(PsiFile file) {
        if (!(file instanceof GoFile go) || DumbService.isDumb(file.getProject()) || go.isGenerated()) {
            return false;
        }
        VirtualFile source = file.getOriginalFile().getVirtualFile();
        if (source == null || !ProjectFileIndex.getInstance(file.getProject()).isInContent(source)) return false;
        var module = ModuleUtilCore.findModuleForPsiElement(file.getOriginalFile());
        if (module == null || module.isDisposed()) return false;
        var sdk = GoSdkService.getInstance(file.getProject()).getSdk(module);
        VirtualFile root = sdk == null ? null : sdk.getSdkRoot();
        if (root != null && (root.findFileByRelativePath("bin/go-original") != null
                || root.findFileByRelativePath("bin/go-original.exe") != null)) return true;

        // Support remote SDKs whose bin directory is invisible to the local VFS.
        for (var dir = source.getParent(); dir != null; dir = dir.getParent()) {
            if (dir.findChild(".gogo-ide") != null) return true;
            if (dir.findChild("go.mod") != null) break;
        }
        return false;
    }
}
