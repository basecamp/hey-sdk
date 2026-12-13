//! Wire-level tests for an account's billing and invoices, and the sudo they sit behind.

mod support;

use hey_sdk::ErrorCode;
use hey_sdk::models::{BillingState, CreateSudoSessionRequestContent};
use serde_json::json;
use wiremock::matchers::{body_json, method, path};
use wiremock::{Mock, MockServer, ResponseTemplate};

use support::client;

#[tokio::test]
async fn get_billing_reads_the_plan_its_prices_and_its_invoices() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/accounts/7/billing.json"))
        .respond_with(ResponseTemplate::new(200).set_body_json(json!({
            "account": {"id": 7, "name": "Basecamp", "purpose": "domains"},
            "state": "paid",
            "subscription": {"name": "HEY for Domains", "price": 12, "frequency": "monthly", "duration": "month", "free": false, "premium": false},
            "price": 99.5,
            "users_count": 3,
            "renews_on": "2027-01-01",
            "credit_card": null,
            "family": {"organizer": false, "can_switch": false, "organizing_account": null},
            "close": "renewal",
            "invoices": [{"id": 42, "created_on": "2026-10-01"}],
            "urls": {"credit_card": "https://app.hey.com/c", "renewal": "https://app.hey.com/r", "families": "https://app.hey.com/f", "family_membership": null}
        })))
        .expect(1)
        .mount(&server)
        .await;

    let billing = client(&server).accounts().get_billing(7).await.unwrap();
    assert_eq!(billing.state, BillingState::Paid);
    assert_eq!(billing.price, Some(99.5));
    assert!((billing.subscription.unwrap().price - 12.0).abs() < f64::EPSILON);
    assert_eq!(billing.renews_on.unwrap().to_string(), "2027-01-01");
    assert!(billing.credit_card.is_none());
    assert_eq!(billing.invoices[0].id, 42);
}

#[tokio::test]
async fn get_invoice_reads_its_signed_address() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/accounts/7/invoices/42.json"))
        .respond_with(
            ResponseTemplate::new(200)
                .set_body_json(json!({"url": "https://queenbee.example.com/i"})),
        )
        .expect(1)
        .mount(&server)
        .await;

    let invoice = client(&server).accounts().get_invoice(7, 42).await.unwrap();
    assert_eq!(invoice.url.expose(), "https://queenbee.example.com/i");
}

#[tokio::test]
async fn sudo_is_asked_for_then_entered_with_the_password_once() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/accounts/7/billing.json"))
        .respond_with(ResponseTemplate::new(403).set_body_json(json!({"error": "sudo_required"})))
        .mount(&server)
        .await;
    Mock::given(method("POST"))
        .and(path("/sessions/sudo.json"))
        .and(body_json(json!({"password": "secret123456"})))
        .respond_with(ResponseTemplate::new(204))
        .expect(1)
        .mount(&server)
        .await;
    Mock::given(method("POST"))
        .and(path("/sessions/sudo.json"))
        .and(body_json(json!({"password": "wrong"})))
        .respond_with(ResponseTemplate::new(429).set_body_json(json!({"error": "rate_limited"})))
        .expect(1)
        .mount(&server)
        .await;

    let sdk = client(&server);
    let error = sdk.accounts().get_billing(7).await.unwrap_err();
    assert_eq!(error.code(), ErrorCode::SudoRequired);
    assert_eq!(error.code().as_str(), "sudo_required");
    assert_eq!(error.http_status(), Some(403));
    assert!(!error.is_retryable());

    let password = CreateSudoSessionRequestContent {
        password: "secret123456".into(),
    };
    sdk.identity().create_sudo_session(&password).await.unwrap();

    let wrong = CreateSudoSessionRequestContent {
        password: "wrong".into(),
    };
    let error = sdk
        .identity()
        .create_sudo_session(&wrong)
        .await
        .unwrap_err();
    assert_eq!(error.code(), ErrorCode::RateLimit);
}

#[tokio::test]
async fn closing_the_account_while_hey_renews_is_a_409_sent_once() {
    let server = MockServer::start().await;
    Mock::given(method("POST"))
        .and(path("/accounts/7/cancellation.json"))
        .respond_with(ResponseTemplate::new(409).set_body_json(json!({"error": "renewal_active"})))
        .expect(1)
        .mount(&server)
        .await;

    let error = client(&server)
        .accounts()
        .create_cancellation(7)
        .await
        .unwrap_err();
    assert_eq!(error.code(), ErrorCode::Api);
}
