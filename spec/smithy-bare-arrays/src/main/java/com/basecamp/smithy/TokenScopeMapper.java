/*
 * Copyright Basecamp, LLC
 * SPDX-License-Identifier: Apache-2.0
 */
package com.basecamp.smithy;

import software.amazon.smithy.model.node.Node;
import software.amazon.smithy.model.node.ObjectNode;
import software.amazon.smithy.model.shapes.OperationShape;
import software.amazon.smithy.model.shapes.ShapeId;
import software.amazon.smithy.model.traits.Trait;
import software.amazon.smithy.openapi.fromsmithy.Context;
import software.amazon.smithy.openapi.fromsmithy.OpenApiMapper;
import software.amazon.smithy.openapi.model.OperationObject;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.stream.Collectors;

/**
 * Writes each operation's {@code @hey.traits#heyTokenScope} as its OpenAPI
 * {@code security}: one requirement per grant in {@code anyOf}, each naming that grant's
 * scopes under the {@code oauth2} scheme, so a generic client reads the alternatives that
 * reach the operation.
 *
 * <p>What a security requirement cannot say, the trait's {@code since} and
 * {@code requires}, stays in behavior-model.json. An operation without the trait keeps the
 * security Smithy gave it: {@code []} for one declaring {@code @auth([])}.
 */
public final class TokenScopeMapper implements OpenApiMapper {

    static final ShapeId TRAIT = ShapeId.from("hey.traits#heyTokenScope");

    @Override
    public OperationObject postProcessOperation(
            Context<? extends Trait> context,
            OperationShape shape,
            OperationObject operation,
            String httpMethodName,
            String path) {
        return shape.findTrait(TRAIT)
                .map(trait -> operation.toBuilder().security(security(trait.toNode().expectObjectNode())).build())
                .orElse(operation);
    }

    static List<Map<String, List<String>>> security(ObjectNode trait) {
        List<Map<String, List<String>>> requirements = new ArrayList<>();
        for (Node grant : trait.expectArrayMember("anyOf").getElements()) {
            List<String> scopes = grant.expectObjectNode().expectArrayMember("scopes").getElements().stream()
                    .map(scope -> scope.expectStringNode().getValue())
                    .collect(Collectors.toList());
            requirements.add(Map.of(HeyOAuth2Converter.SCHEME, scopes));
        }
        return requirements;
    }
}
