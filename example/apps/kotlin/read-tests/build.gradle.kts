import org.jetbrains.kotlin.gradle.dsl.JvmTarget

plugins {
    kotlin("jvm") version "2.1.21"
    kotlin("plugin.serialization") version "2.1.21"
}

repositories {
    mavenCentral()
}

dependencies {
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-core:1.10.2")
    implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.8.1")
    testImplementation(kotlin("test-junit"))
}

java {
    sourceCompatibility = JavaVersion.VERSION_17
    targetCompatibility = JavaVersion.VERSION_17
}

kotlin {
    compilerOptions {
        jvmTarget.set(JvmTarget.JVM_17)
    }
    sourceSets {
        main {
            kotlin.srcDir("build/generated-kotlin")
        }
    }
}

tasks.test {
    testLogging {
        events("passed", "failed", "skipped")
    }
}

val liveReadClasspath = layout.buildDirectory.file("live-read-classpath.txt")
tasks.register("writeLiveReadClasspath") {
    dependsOn(tasks.testClasses)
    val classpath = sourceSets.named("test").get().runtimeClasspath
    inputs.files(classpath)
    outputs.file(liveReadClasspath)
    doLast {
        liveReadClasspath.get().asFile.writeText(classpath.asPath)
    }
}
