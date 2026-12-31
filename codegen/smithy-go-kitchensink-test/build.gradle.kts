/*
 * Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
 *
 * Licensed under the Apache License, Version 2.0 (the "License").
 * You may not use this file except in compliance with the License.
 * A copy of the License is located at
 *
 *  http://aws.amazon.com/apache2.0
 *
 * or in the "license" file accompanying this file. This file is distributed
 * on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either
 * express or implied. See the License for the specific language governing
 * permissions and limitations under the License.
 */

// Generates a Go client from model/ with the in-tree smithy-go-codegen and
// copies it into internal/kitchensinktest/, where hand-written tests compile
// and exercise it. See internal/kitchensinktest/README.md.

extra["displayName"] = "Smithy :: Go :: Codegen :: Kitchen Sink Test"
extra["moduleName"] = "software.amazon.smithy.go.codegen.kitchensinktest"

tasks["jar"].enabled = false

buildscript {
    val smithyVersion: String by project
    repositories {
        mavenLocal()
        mavenCentral()
    }
    dependencies {
        "classpath"("software.amazon.smithy:smithy-cli:$smithyVersion")
    }
}

plugins {
    val smithyGradleVersion: String by project
    id("software.amazon.smithy") version smithyGradleVersion
}

repositories {
    mavenLocal()
    mavenCentral()
}

dependencies {
    implementation(project(":smithy-go-codegen"))
    // Integrations only the kitchen sink enables, such as waiters (see
    // src/main/resources/META-INF/services). They are not registered by
    // default in smithy-go-codegen.
    implementation(files("src/main/resources"))
}

// Copies the generated client into the checked-in Go module, preserving the
// hand-written _test.go files there. Runs as part of `./gradlew build`.
val copyGoCodegen = tasks.register<Exec>("copyGoCodegen") {
    dependsOn("smithyBuildJar")
    val generated = layout.buildDirectory.dir("smithyprojections/${project.name}/rpcv2cbor/go-codegen")
    commandLine(
        "$projectDir/copy-go-codegen.sh",
        generated.get().asFile.absolutePath,
        "${rootDir}/../internal/kitchensinktest/rpcv2cbor",
        "../../..",
    )
}

tasks["build"].finalizedBy(copyGoCodegen)
