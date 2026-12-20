import Foundation
import XCTest

@testable import Hey

final class MessagesAttachmentsTests: XCTestCase {
    func testAMessageListsItsAttachmentsByPosition() async throws {
        let hey = mockHey(ok(
            #"[{"attachment":1,"filename":"invoice.pdf","content_type":"application/pdf","byte_size":52000},{"attachment":2,"filename":"notes.txt","content_type":"text/plain","byte_size":300}]"#
        ))
        let attachments = try await hey.client().messages.listAttachments(messageId: 42)
        XCTAssertEqual(attachments.map(\.attachment), [1, 2])
        XCTAssertEqual(attachments.map(\.filename), ["invoice.pdf", "notes.txt"])
        XCTAssertEqual(hey.requests[0].path, "/messages/42/attachments.json")
    }

    func testAnAttachmentIsDescribedByItsPositionUnderItsMessage() async throws {
        let hey = mockHey(ok(
            #"{"filename":"notes.txt","content_type":"text/plain","byte_size":300000,"page_count":null,"text":"Hello","text_truncated":true}"#
        ))
        let log = OperationLog()
        let attachment = try await hey.client(hooks: log).messages.getAttachment(messageId: 42, attachment: 2)
        XCTAssertEqual(attachment.filename, "notes.txt")
        XCTAssertEqual(attachment.contentType, "text/plain")
        XCTAssertEqual(attachment.byteSize, 300000)
        XCTAssertNil(attachment.pageCount)
        XCTAssertEqual(attachment.text, "Hello")
        XCTAssertEqual(attachment.textTruncated, true)
        XCTAssertEqual(hey.requests.count, 1)
        XCTAssertEqual(hey.requests[0].method, "GET")
        XCTAssertEqual(hey.requests[0].path, "/messages/42/attachments/2.json")
        XCTAssertEqual(log.started, ["Messages.GetMessageAttachment:attachment:false:2"])
    }

    func testAPdfAttachmentCountsItsPages() async throws {
        let hey = mockHey(ok(#"{"filename":"invoice.pdf","content_type":"application/pdf","byte_size":52000,"page_count":3}"#))
        let attachment = try await hey.client().messages.getAttachment(messageId: 42, attachment: 1)
        XCTAssertEqual(attachment.pageCount, 3)
        XCTAssertNil(attachment.text)
        XCTAssertNil(attachment.textTruncated)
    }

    func testAPageIsRenderedAsABase64Jpeg() async throws {
        let hey = mockHey(ok(#"{"page":2,"page_count":3,"content_type":"image/jpeg","image":"/9j/4AAQSkZJRg=="}"#))
        let log = OperationLog()
        let page = try await hey.client(hooks: log).messages.getAttachmentPage(messageId: 42, attachment: 1, page: 2)
        XCTAssertEqual(page.page, 2)
        XCTAssertEqual(page.pageCount, 3)
        XCTAssertEqual(page.contentType, "image/jpeg")
        XCTAssertEqual(page.image, "/9j/4AAQSkZJRg==")
        XCTAssertEqual(hey.requests[0].path, "/messages/42/attachments/1/pages/2.json")
        XCTAssertEqual(log.started, ["Messages.GetMessageAttachmentPage:attachment_page:false:2"])
    }

    func testAPageHeyCannotRenderSaysWhy() async throws {
        let hey = mockHey(status(422, #"{"error":"password_protected"}"#))
        let error = await assertThrows(
            HeyError.codeValidation,
            try await hey.client().messages.getAttachmentPage(messageId: 42, attachment: 1, page: 1))
        XCTAssertEqual(error?.fieldErrors.map(\.message), ["password_protected"])
    }

    func testAnAttachmentOfAMessageInSpamIsForbidden() async throws {
        let hey = mockHey(status(403, #"{"error":"spam"}"#))
        await assertThrows(
            HeyError.codeForbidden, try await hey.client().messages.getAttachment(messageId: 42, attachment: 1))
    }

    func testAnAttachmentNotOnTheMessageIsNotFound() async throws {
        let hey = mockHey(status(404))
        await assertThrows(
            HeyError.codeNotFound,
            try await hey.client().messages.getAttachmentPage(messageId: 42, attachment: 1, page: 9))
    }
}
