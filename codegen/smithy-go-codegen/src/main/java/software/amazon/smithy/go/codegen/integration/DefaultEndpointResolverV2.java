package software.amazon.smithy.go.codegen.integration;

import static software.amazon.smithy.go.codegen.GoWriter.goTemplate;
import static software.amazon.smithy.go.codegen.SymbolUtils.buildPackageSymbol;

import java.util.List;
import software.amazon.smithy.go.codegen.GoCodegenContext;
import software.amazon.smithy.go.codegen.endpoints.EndpointResolutionGenerator;
import software.amazon.smithy.rulesengine.traits.EndpointBddTrait;
import software.amazon.smithy.rulesengine.traits.EndpointRuleSetTrait;

/**
 * Installs the generated endpoint resolver unless the caller supplied one. Services without
 * endpoint rules use the client's BaseEndpoint directly.
 *
 * <p>AWS SDK clients initialize EndpointResolverV2 through their own endpoint resolution codegen, so they replace this
 * integration via {@link Replaces}.
 */
public class DefaultEndpointResolverV2 implements GoIntegration {
    @Override
    public List<RuntimeClientPlugin> getClientPlugins() {
        return List.of(
                RuntimeClientPlugin.builder()
                        .addEndpointBuiltinBinding("SDK::Endpoint", goTemplate("options.BaseEndpoint"))
                        .addConfigFieldResolver(ConfigFieldResolver.builder()
                                .resolver(buildPackageSymbol("resolveEndpointResolverV2"))
                                .location(ConfigFieldResolver.Location.CLIENT)
                                .target(ConfigFieldResolver.Target.FINALIZATION)
                                .build())
                        .build()
        );
    }

    @Override
    public void writeAdditionalFiles(GoCodegenContext ctx) {
        var service = ctx.service();
        var resolver = service.hasTrait(EndpointRuleSetTrait.class) || service.hasTrait(EndpointBddTrait.class)
                ? EndpointResolutionGenerator.NEW_RESOLVER_FUNC_NAME + "()"
                : "&resolver{baseEndpoint: options.BaseEndpoint}";

        ctx.writerDelegator().useFileWriter("endpoints.go", ctx.settings().getModuleName(), goTemplate("""
                func resolveEndpointResolverV2(options *Options) {
                    if options.EndpointResolverV2 == nil {
                        options.EndpointResolverV2 = $L
                    }
                }
                """, resolver));
    }
}
