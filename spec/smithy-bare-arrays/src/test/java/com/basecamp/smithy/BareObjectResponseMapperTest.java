/*
 * Copyright Basecamp, LLC
 * SPDX-License-Identifier: Apache-2.0
 */
package com.basecamp.smithy;

import org.junit.jupiter.api.Test;
import software.amazon.smithy.model.node.Node;

import static org.junit.jupiter.api.Assertions.*;

class BareObjectResponseMapperTest {
    private final BareObjectResponseMapper mapper = new BareObjectResponseMapper();

    @Test
    void aResponseWrappingOneRecordIsUnwrapped() {
        assertTrue(mapper.shouldTransform("GetWorldPostResponseContent", wrapping("WorldPostResponse")));
    }

    @Test
    void anErrorBodyKeepsItsEnvelope() {
        assertFalse(mapper.shouldTransform("WorldPostInvalidErrorResponseContent", wrapping("WorldPostFieldErrors")));
    }

    private static Node wrapping(String target) {
        return Node.parse("{\"type\":\"object\",\"properties\":{\"member\":{\"$ref\":\"#/components/schemas/" + target + "\"}}}");
    }
}
