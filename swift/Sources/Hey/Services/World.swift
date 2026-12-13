import Foundation

/// The part a subscriber import is read from.
private let importPart = "world_list_import[source]"

/// The file name an import falls back to when the caller names none.
private let defaultImportFilename = "subscribers.csv"

/// HEY World — the blog you write by sending an email. A post is created by emailing
/// ``WorldService/worldAddress`` and the subscriber list is a CSV stream; the lists and posts are
/// read, edited, deleted and pinned in JSON through the generated surface this extends.
extension WorldService {
    /// The recipient that turns a message into a HEY World post.
    public static let worldAddress = "world@hey.com"

    /// Writes a HEY World post by sending a message to ``worldAddress``, and answers the post's
    /// token — the handle ``updatePost(token:subject:content:)`` and ``deletePost(token:)`` take.
    /// HEY answers a publish with a redirect to the post, `/world/posts/{token}`, where the token is
    /// lowercase hexadecimal, which is the success and is not followed. Any other redirect or 2xx, a redirect to a draft HEY kept unsent or to an
    /// account page included (HEY's account guards send a write to one before it runs), is an API
    /// error carrying the status and request id.
    public func publish(subject: String, content: String) async throws -> String {
        let info = writeInfo(service: "World", operation: "PublishWorldPost", resourceType: "world_post")
        // The sender read and the post are one operation, both requests quiet inside it, so a
        // sender lookup that fails ends the publish the hooks heard start, with that failure.
        return try await client.asOperation(info) {
            let senderId = try await client.defaultSenderId(quiet: true)
            var operation = client.form(.post, "/messages", success: .redirectsTo("/world/posts/{hex}"))
            operation.info = info
            operation.form([
                ("acting_sender_id", String(senderId)),
                ("message[subject]", subject),
                ("message[content]", content),
                ("entry[addressed][directly]", Self.worldAddress),
                ("entry[status]", "active"),
            ])
            operation.quiet()
            // The answer is checked before it is handed back, so a message that became something
            // other than a post fails here. By the time it is read it is the redirect to a post,
            // whose last segment is the token.
            return try await client.execute(operation) { response in
                formRedirectSegments(FormResponse.of(response).location ?? "")?.last ?? ""
            }
        }
    }

    /// Edits a published post. An empty subject or content is left off the wire, and so left as it
    /// was. The generated ``updatePost(postToken:body:)`` takes the same request as a body.
    public func updatePost(token: String, subject: String, content: String) async throws {
        _ = try await updatePost(
            postToken: token,
            body: UpdateWorldPostRequestContent(
                worldPost: WorldPostParams(subject: subject.isEmpty ? nil : subject, content: content.isEmpty ? nil : content)
            )
        )
    }

    /// Takes a post off HEY World, as the generated ``deletePost(postToken:)`` does.
    public func deletePost(token: String) async throws {
        try await deletePost(postToken: token)
    }

    /// The confirmed subscribers of a list as CSV, with the columns `email_address` and
    /// `subscribed_at`. The list is named by its author's email address, which goes into the path
    /// escaped as every modelled route escapes a parameter, so the `@` goes out as `%40`.
    public func exportSubscribers(listEmailAddress: String) async throws -> Data {
        var operation = client.request(.get, "/world/lists/\(percentEncodeComponent(listEmailAddress))/export.csv")
        operation.info = OperationInfo(service: "World", operation: "ExportWorldSubscribers", resourceType: "world_list", isMutation: false)
        operation.withoutJSONSuffix()
        operation.accept = "text/csv"
        return try await client.execute(operation) { $0.body }
    }

    /// Uploads a CSV of subscribers to a list. A blank `filename` becomes `subscribers.csv`, and
    /// one that does not already end in `.csv` gets it added: HEY reads the import by its
    /// extension.
    ///
    /// HEY answers an upload it accepted with a redirect to the import,
    /// `/world/lists/{list}/imports/{id}`, and processes the file in the background: a return
    /// means HEY accepted the import, not that it added the subscribers, and the processing can
    /// still fail. Any other redirect or success is not a confirmed import, and the redirect is not
    /// followed.
    ///
    /// - Throws: ``HeyError/usage(message:hint:)`` before anything is sent when `filename`
    ///   carries a line break; ``HeyError/api(message:httpStatus:retryable:detail:)``, with the
    ///   status and request id, for any redirect or success but the import, as HEY sends a file it
    ///   refuses back to the upload form, `/world/lists/{list}/imports/new`, and its account guards
    ///   send a write to an account page before it runs. An error status maps as any request's
    ///   does, so a 422 is a validation error.
    public func importSubscribers(listEmailAddress: String, filename: String, csv: Data) async throws {
        let (contentType, body) = try subscriberImportBody(filename: filename, csv: csv)
        var operation = client.form(
            .post, "/world/lists/\(percentEncodeComponent(listEmailAddress))/imports", success: .redirectsTo("/world/lists/*/imports/#"))
        operation.info = writeInfo(service: "World", operation: "ImportWorldSubscribers", resourceType: "world_list")
        operation.bodyBytes(contentType: contentType, body)
        try await client.sendVoid(operation)
    }
}


/// The CSV wrapped in the multipart form the import endpoint expects, and the content type naming
/// the boundary it was built with.
func subscriberImportBody(filename: String, csv: Data) throws -> (contentType: String, body: Data) {
    // The filename goes into a header line of the multipart body as written; a line break in it
    // would end that line and start another part's headers.
    if filename.unicodeScalars.contains(where: { $0 == "\r" || $0 == "\n" }) {
        throw HeyError.usage(message: "a subscriber import filename cannot contain a line break")
    }
    let boundary = (0..<16).map { _ in String(format: "%02x", UInt8.random(in: .min ... .max)) }.joined()
    let head = "--\(boundary)\r\nContent-Disposition: form-data; name=\"\(importPart)\"; filename=\"\(escapeQuotes(importFilename(filename)))\"\r\nContent-Type: application/octet-stream\r\n\r\n"
    let tail = "\r\n--\(boundary)--\r\n"
    var body = Data(head.utf8)
    body.append(csv)
    body.append(Data(tail.utf8))
    return ("multipart/form-data; boundary=\(boundary)", body)
}

/// The same case-sensitive suffix check Go makes, so every SDK sends the same filename.
func importFilename(_ filename: String) -> String {
    if filename.isEmpty { return defaultImportFilename }
    return filename.hasSuffix(".csv") ? filename : "\(filename).csv"
}

/// A quote or a backslash would end the header field early, so both are escaped the way Go's
/// `mime/multipart` escapes them.
private func escapeQuotes(_ text: String) -> String {
    text.replacingOccurrences(of: "\\", with: "\\\\").replacingOccurrences(of: "\"", with: "\\\"")
}
