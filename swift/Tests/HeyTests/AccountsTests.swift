import Foundation
import XCTest

@testable import Hey

final class AccountsTests: XCTestCase {
    func testGetBillingReadsThePlanItsPricesAndItsInvoices() async throws {
        let hey = mockHey(ok(billing))
        let result = try await hey.client().accounts.getBilling(accountId: 7)
        XCTAssertEqual(hey.requests[0].path, "/accounts/7/billing.json")
        XCTAssertEqual(result.state, .paid)
        XCTAssertEqual(result.price, 99.5)
        XCTAssertEqual(result.subscription?.price, 12)
        XCTAssertEqual(result.renewsOn?.description, "2027-01-01")
        XCTAssertNil(result.creditCard)
        XCTAssertEqual(result.invoices.map(\.id), [42])
    }

    func testInvoiceAddressIsRead() async throws {
        let hey = mockHey(ok(#"{"url":"https://queenbee.example.com/i"}"#))
        let invoice = try await hey.client().accounts.getInvoice(accountId: 7, invoiceId: 42)
        XCTAssertEqual(invoice.url.expose(), "https://queenbee.example.com/i")
        XCTAssertEqual(hey.requests.map(\.path), ["/accounts/7/invoices/42.json"])
    }

    func testARefusalForWantOfSudoIsToldApartFromAnyOtherAndNeverRetried() async throws {
        let hey = mockHey(
            status(403, #"{"error":"sudo_required","sudo_url":"https://app.hey.com/sessions/sudo/new"}"#),
            status(403, #"{"error":"sudo_required"}"#),
            status(403, #"{"error":"Forbidden"}"#))
        let client = try hey.client()
        let read = await assertThrows(HeyError.codeSudoRequired, try await client.accounts.getBilling(accountId: 7))
        XCTAssertEqual(read?.isSudoRequired, true)
        await assertThrows(HeyError.codeSudoRequired, try await client.accounts.createCancellation(accountId: 7))
        let owner = await assertThrows(HeyError.codeForbidden, try await client.accounts.getBilling(accountId: 7))
        XCTAssertEqual(owner?.isSudoRequired, false, "the owner's refusal is not a want of sudo")
        XCTAssertEqual(hey.requests.count, 3, "a refusal is never sent again")
    }

    func testSudoIsEnteredWithThePasswordOnceAndNeverRetried() async throws {
        let hey = mockHey(status(204), status(429, #"{"error":"rate_limited"}"#))
        let client = try hey.client()
        try await client.identity.createSudoSession(body: CreateSudoSessionRequestContent(password: "secret123456"))
        XCTAssertEqual(hey.requests[0].path, "/sessions/sudo.json")
        XCTAssertEqual(hey.requests[0].body, #"{"password":"secret123456"}"#)

        await assertThrows(HeyError.codeRateLimit, try await client.identity.createSudoSession(body: CreateSudoSessionRequestContent(password: "wrong")))
        XCTAssertEqual(hey.requests.count, 2)
    }

    func testClosingTheAccountPostsOnceAndAnswersNothing() async throws {
        let hey = mockHey(status(204))
        try await hey.client().accounts.createCancellation(accountId: 7)
        XCTAssertEqual(hey.requests.count, 1)
        XCTAssertEqual(hey.requests[0].method, "POST")
        XCTAssertEqual(hey.requests[0].path, "/accounts/7/cancellation.json")
    }

    private let billing = #"{"account":{"id":7,"name":"Basecamp","purpose":"domains"},"state":"paid","subscription":{"name":"HEY for Domains","price":12,"frequency":"monthly","duration":"month","free":false,"premium":false},"price":99.5,"users_count":3,"renews_on":"2027-01-01","credit_card":null,"family":{"organizer":false,"can_switch":false,"organizing_account":null},"close":"renewal","invoices":[{"id":42,"created_on":"2026-10-01"}],"urls":{"credit_card":"https://app.hey.com/c","renewal":"https://app.hey.com/r","families":"https://app.hey.com/f","family_membership":null}}"#
}
