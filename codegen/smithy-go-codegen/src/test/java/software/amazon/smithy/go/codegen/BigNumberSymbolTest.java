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

package software.amazon.smithy.go.codegen;

import static org.hamcrest.MatcherAssert.assertThat;
import static org.hamcrest.Matchers.equalTo;

import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import software.amazon.smithy.model.Model;
import software.amazon.smithy.model.node.Node;
import software.amazon.smithy.model.node.ObjectNode;
import software.amazon.smithy.model.shapes.ShapeId;

public class BigNumberSymbolTest {
    private static final String MODEL = """
            $version: "2.0"

            namespace smithy.go.test

            service Test {
                version: "1"
            }

            structure Members {
                bigInteger: BigInteger
                bigDecimal: BigDecimal
            }
            """;

    private static GoSettings settings(boolean useLegacySerde) {
        return GoSettings.from(ObjectNode.builder()
                .withMember("service", "smithy.go.test#Test")
                .withMember("module", "github.com/aws/aws-sdk-go-v2/test")
                .withMember("useLegacySerde", Node.from(useLegacySerde))
                .build());
    }

    @ParameterizedTest
    @CsvSource({
            "false, bigInteger, *big.Int",
            "false, bigDecimal, *smithy.BigDecimal",
            "true, bigInteger, *big.Int",
            "true, bigDecimal, *big.Float",
    })
    public void testBigNumberSymbols(boolean useLegacySerde, String member, String expected) {
        var model = Model.assembler()
                .addUnparsedModel("model.smithy", MODEL)
                .assemble().unwrap();
        var provider = new SymbolVisitor(model, settings(useLegacySerde));
        var shape = model.expectShape(ShapeId.from("smithy.go.test#Members$" + member));

        assertThat(provider.toSymbol(shape).getName(), equalTo(expected));
    }
}
