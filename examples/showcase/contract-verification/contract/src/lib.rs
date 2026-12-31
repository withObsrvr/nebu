#![no_std]

use soroban_sdk::{
    contract, contracterror, contractevent, contractimpl, symbol_short, token, Address, Env,
    MuxedAddress, Symbol,
};

const MAX_SERVICE_FEE: i128 = 10_000_000;

#[contracterror]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
#[repr(u32)]
pub enum PaymentError {
    InvalidAmount = 1,
    RepeatedParty = 2,
    CounterOverflow = 3,
}

#[contractevent(topics = ["paid", "v1"])]
#[derive(Clone, Debug, Eq, PartialEq)]
pub struct Paid {
    pub reference: Symbol,
    pub payer: Address,
    pub merchant: Address,
    pub fee_recipient: Address,
    pub asset: Address,
    pub principal: i128,
    pub fee: i128,
}

#[contract]
pub struct ShowcasePayment;

#[contractimpl]
impl ShowcasePayment {
    pub fn count(env: Env) -> u32 {
        env.storage()
            .instance()
            .get(&symbol_short!("count"))
            .unwrap_or(0)
    }

    #[allow(clippy::too_many_arguments)]
    pub fn pay(
        env: Env,
        reference: Symbol,
        payer: Address,
        merchant: Address,
        fee_recipient: Address,
        asset: Address,
        principal: i128,
        fee: i128,
    ) -> Result<u32, PaymentError> {
        if principal <= 0 || !(0..=MAX_SERVICE_FEE).contains(&fee) || fee > principal {
            return Err(PaymentError::InvalidAmount);
        }
        if payer == merchant || payer == fee_recipient || merchant == fee_recipient {
            return Err(PaymentError::RepeatedParty);
        }

        payer.require_auth();
        let next = Self::count(env.clone())
            .checked_add(1)
            .ok_or(PaymentError::CounterOverflow)?;
        let token = token::TokenClient::new(&env, &asset);
        token.transfer(&payer, &MuxedAddress::from(merchant.clone()), &principal);
        if fee != 0 {
            token.transfer(&payer, &MuxedAddress::from(fee_recipient.clone()), &fee);
        }
        env.storage().instance().set(&symbol_short!("count"), &next);
        Paid {
            reference,
            payer,
            merchant,
            fee_recipient,
            asset,
            principal,
            fee,
        }
        .publish(&env);
        Ok(next)
    }
}

#[cfg(test)]
mod test;
