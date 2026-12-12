/*
 * Copyright Basecamp, LLC
 * SPDX-License-Identifier: Apache-2.0
 */
package com.basecamp.smithy;

import software.amazon.smithy.jsonschema.JsonSchemaMapper;
import software.amazon.smithy.model.traits.Trait;
import software.amazon.smithy.openapi.fromsmithy.OpenApiMapper;
import software.amazon.smithy.openapi.fromsmithy.SecuritySchemeConverter;
import software.amazon.smithy.openapi.fromsmithy.Smithy2OpenApiExtension;

import java.util.List;

/**
 * Smithy extension that registers the BareArrayResponseMapper and
 * BareObjectResponseMapper for transforming wrapped Smithy output
 * structures into bare array/object schemas matching the HEY API's
 * actual response format, and the WireFormatSchemaMapper, which writes date
 * formats and open enums onto the JSON schemas. It also writes HEY's OAuth 2.0 scheme
 * (HeyOAuth2Converter) and each operation's token scope as its security
 * (TokenScopeMapper).
 *
 * <p>This class is discovered via Java SPI and automatically registers
 * the mappers when Smithy builds OpenAPI specifications.
 */
public final class BareArrayExtension implements Smithy2OpenApiExtension {

    @Override
    public List<OpenApiMapper> getOpenApiMappers() {
        return List.of(new BareArrayResponseMapper(), new BareObjectResponseMapper(), new TokenScopeMapper());
    }

    @Override
    public List<SecuritySchemeConverter<? extends Trait>> getSecuritySchemeConverters() {
        return List.of(new HeyOAuth2Converter());
    }

    @Override
    public List<JsonSchemaMapper> getJsonSchemaMappers() {
        return List.of(new WireFormatSchemaMapper());
    }
}
