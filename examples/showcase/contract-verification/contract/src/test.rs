use super::*;
use soroban_sdk::{
    events::Event,
    testutils::{Address as _, Events as _},
};

struct Scenario {
    env: Env,
    contract: Address,
    payer: Address,
    merchant: Address,
    fee: Address,
    asset: Address,
}

impl Scenario {
    fn new() -> Self {
        let env = Env::default();
        let payer = Address::generate(&env);
        let merchant = Address::generate(&env);
        let fee = Address::generate(&env);
        let admin = Address::generate(&env);
        let asset = env
            .register_stellar_asset_contract_v2(admin.clone())
            .address();
        token::StellarAssetClient::new(&env, &asset)
            .mock_all_auths()
            .mint(&payer, &100_000_000);
        let contract = env.register(ShowcasePayment, ());
        Self {
            env,
            contract,
            payer,
            merchant,
            fee,
            asset,
        }
    }

    fn client(&self) -> ShowcasePaymentClient<'_> {
        ShowcasePaymentClient::new(&self.env, &self.contract)
    }
}

#[test]
fn pays_principal_and_service_fee_and_emits_event() {
    let s = Scenario::new();
    let reference = symbol_short!("case1");
    let client = s.client();
    assert_eq!(client.count(), 0);
    let (principal, fee) = (12_500_000, 100_000);
    assert_eq!(
        client.mock_all_auths().pay(
            &reference,
            &s.payer,
            &s.merchant,
            &s.fee,
            &s.asset,
            &principal,
            &fee,
        ),
        1
    );
    assert_eq!(s.env.auths()[0].0, s.payer);
    let observed = s.env.events().all().filter_by_contract(&s.contract);
    assert_eq!(client.count(), 1);
    let token = token::TokenClient::new(&s.env, &s.asset);
    assert_eq!(token.balance(&s.merchant), principal);
    assert_eq!(token.balance(&s.fee), fee);
    assert_eq!(token.balance(&s.payer), 100_000_000 - principal - fee);
    let expected = Paid {
        reference,
        payer: s.payer.clone(),
        merchant: s.merchant.clone(),
        fee_recipient: s.fee.clone(),
        asset: s.asset.clone(),
        principal,
        fee,
    };
    assert_eq!(
        observed,
        soroban_sdk::vec![
            &s.env,
            (
                s.contract.clone(),
                expected.topics(&s.env),
                expected.data(&s.env)
            )
        ]
    );
}

#[test]
fn zero_fee_skips_service_transfer() {
    let s = Scenario::new();
    s.client().mock_all_auths().pay(
        &symbol_short!("case2"),
        &s.payer,
        &s.merchant,
        &s.fee,
        &s.asset,
        &10,
        &0,
    );
    let token = token::TokenClient::new(&s.env, &s.asset);
    assert_eq!(token.balance(&s.merchant), 10);
    assert_eq!(token.balance(&s.fee), 0);
    assert_eq!(s.client().count(), 1);
}

#[test]
fn invalid_amount_and_repeated_party_fail_without_increment() {
    let s = Scenario::new();
    let client = s.client();
    for (principal, fee) in [
        (0, 0),
        (-1, 0),
        (10, -1),
        (10, 11),
        (20_000_000, MAX_SERVICE_FEE + 1),
    ] {
        assert_eq!(
            client.try_pay(
                &symbol_short!("invalid"),
                &s.payer,
                &s.merchant,
                &s.fee,
                &s.asset,
                &principal,
                &fee
            ),
            Err(Ok(PaymentError::InvalidAmount))
        );
    }
    assert_eq!(
        client.try_pay(
            &symbol_short!("repeat"),
            &s.payer,
            &s.payer,
            &s.fee,
            &s.asset,
            &10,
            &0
        ),
        Err(Ok(PaymentError::RepeatedParty))
    );
    assert_eq!(client.count(), 0);
}

#[test]
fn missing_payer_authorization_fails() {
    let s = Scenario::new();
    assert!(s
        .client()
        .try_pay(
            &symbol_short!("noauth"),
            &s.payer,
            &s.merchant,
            &s.fee,
            &s.asset,
            &10,
            &0
        )
        .is_err());
    assert_eq!(s.client().count(), 0);
}
