plugins {
    java
    id("org.jetbrains.intellij.platform") version "2.20.1"
}

group = "dev.gogo"
version = "0.1.11"

val goLandHome = providers.gradleProperty("goLandHome")
    .orElse(providers.environmentVariable("GOLAND_HOME"))
    .orElse("C:/Program Files/JetBrains/GoLand 2025.3")

repositories {
    mavenCentral()
    intellijPlatform { defaultRepositories() }
}

dependencies {
    intellijPlatform {
        local(goLandHome)
        bundledPlugin("org.jetbrains.plugins.go")
    }
    compileOnly("org.projectlombok:lombok:1.18.48")
    annotationProcessor("org.projectlombok:lombok:1.18.48")
}

java { toolchain.languageVersion.set(JavaLanguageVersion.of(25)) }

intellijPlatform {
    pluginConfiguration {
        ideaVersion {
            sinceBuild.set("263.7307")
            untilBuild.set("263.*")
        }
    }
}
