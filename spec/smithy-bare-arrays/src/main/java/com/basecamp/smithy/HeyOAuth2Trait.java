/*
 * Copyright Basecamp, LLC
 * SPDX-License-Identifier: Apache-2.0
 */
package com.basecamp.smithy;

import software.amazon.smithy.model.node.Node;
import software.amazon.smithy.model.node.ObjectNode;
import software.amazon.smithy.model.shapes.ShapeId;
import software.amazon.smithy.model.traits.AbstractTrait;
import software.amazon.smithy.model.traits.Trait;

/**
 * {@code @hey.traits#heyOAuth2}, defined in spec/hey-traits.smithy. Smithy's OpenAPI
 * converter finds an auth scheme's converter by the Java class of its trait, so the trait
 * needs a class of its own; a dynamic trait's class would match any other one on the service.
 */
public final class HeyOAuth2Trait extends AbstractTrait {

    public static final ShapeId ID = ShapeId.from("hey.traits#heyOAuth2");

    private final ObjectNode config;

    public HeyOAuth2Trait(ObjectNode config) {
        super(ID, config.getSourceLocation());
        this.config = config;
    }

    public ObjectNode getConfig() {
        return config;
    }

    @Override
    protected Node createNode() {
        return config;
    }

    public static final class Provider extends AbstractTrait.Provider {
        public Provider() {
            super(ID);
        }

        @Override
        public Trait createTrait(ShapeId target, Node value) {
            return new HeyOAuth2Trait(value.expectObjectNode());
        }
    }
}
