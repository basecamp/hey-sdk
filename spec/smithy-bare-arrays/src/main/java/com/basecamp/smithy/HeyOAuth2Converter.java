/*
 * Copyright Basecamp, LLC
 * SPDX-License-Identifier: Apache-2.0
 */
package com.basecamp.smithy;

import software.amazon.smithy.model.node.ObjectNode;
import software.amazon.smithy.model.shapes.EnumShape;
import software.amazon.smithy.model.shapes.Shape;
import software.amazon.smithy.model.shapes.ShapeId;
import software.amazon.smithy.model.traits.DocumentationTrait;
import software.amazon.smithy.model.traits.Trait;
import software.amazon.smithy.openapi.OpenApiException;
import software.amazon.smithy.openapi.fromsmithy.Context;
import software.amazon.smithy.openapi.fromsmithy.SecuritySchemeConverter;
import software.amazon.smithy.openapi.model.SecurityScheme;

import java.util.List;
import java.util.Map;

/**
 * Writes {@code @hey.traits#heyOAuth2} on the service as the OpenAPI {@code oauth2}
 * security scheme: the authorization code flow at the trait's URLs, with every
 * {@code hey.traits#HeyScope} value as a scope, described by its documentation.
 *
 * <p>The service-wide requirement is {@code full}:
 * HEY refuses a scoped token any action that declares no scope, so {@code full} is what an
 * undeclared operation needs. {@link TokenScopeMapper} writes each operation's own.
 */
public final class HeyOAuth2Converter implements SecuritySchemeConverter<HeyOAuth2Trait> {

    static final ShapeId SCOPES = ShapeId.from("hey.traits#HeyScope");
    static final String SCHEME = "oauth2";
    static final String FULL = "full";

    @Override
    public Class<HeyOAuth2Trait> getAuthSchemeType() {
        return HeyOAuth2Trait.class;
    }

    @Override
    public String getOpenApiAuthSchemeName() {
        return SCHEME;
    }

    @Override
    public SecurityScheme createSecurityScheme(Context<? extends Trait> context, HeyOAuth2Trait trait) {
        ObjectNode config = trait.getConfig();

        ObjectNode.Builder flow = ObjectNode.builder()
                .withMember("authorizationUrl", config.expectStringMember("authorizationUrl"))
                .withMember("tokenUrl", config.expectStringMember("tokenUrl"));
        config.getStringMember("refreshUrl").ifPresent(url -> flow.withMember("refreshUrl", url));
        flow.withMember("scopes", scopes(context));

        SecurityScheme.Builder scheme = SecurityScheme.builder()
                .type("oauth2")
                .flows(ObjectNode.builder().withMember("authorizationCode", flow.build()).build());
        config.getStringMember("description").ifPresent(description -> scheme.description(description.getValue()));
        return scheme.build();
    }

    @Override
    public List<String> createSecurityRequirements(
            Context<? extends Trait> context, HeyOAuth2Trait trait, Shape shape) {
        return List.of(FULL);
    }

    private static ObjectNode scopes(Context<? extends Trait> context) {
        EnumShape scopes = context.getModel().getShape(SCOPES)
                .flatMap(shape -> shape.asEnumShape())
                .orElseThrow(() -> new OpenApiException(SCOPES + " must be an enum of the OAuth scopes"));

        ObjectNode.Builder node = ObjectNode.builder();
        for (Map.Entry<String, String> value : scopes.getEnumValues().entrySet()) {
            String documentation = scopes.getAllMembers().get(value.getKey())
                    .getTrait(DocumentationTrait.class)
                    .map(DocumentationTrait::getValue)
                    .orElseThrow(() -> new OpenApiException(SCOPES + "$" + value.getKey() + " needs documentation"));
            node.withMember(value.getValue(), documentation.replaceAll("\\s+", " ").trim());
        }
        return node.build();
    }
}
