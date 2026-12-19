//! Making collections and filing threads into them, on top of the generated collection
//! routes.

use crate::error::Error;
use crate::generated::types::{
    Collection, CollectionParams, CollectionPayload, CreateCollectionRequestContent,
    UpdateCollectionRequestContent,
};

pub use crate::generated::services::collections::*;

/// What a new collection is made of.
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct CreateCollectionParams {
    /// What the collection is called.
    pub name: String,
    /// The blurb shown under the name.
    pub summary: Option<String>,
    /// The account that owns it. `None` leaves HEY to pick your first.
    pub account_id: Option<i64>,
}

/// What an edit changes about a collection. A field left `None` is left off the wire, and HEY
/// leaves what a request does not name alone.
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct UpdateCollectionParams {
    /// A new name. An empty name is left off the wire like `None`: HEY would keep a collection
    /// with no name, which nothing in HEY makes.
    pub name: Option<String>,
    /// A new blurb under the name. `Some("")` clears it.
    pub summary: Option<String>,
}

impl Collections<'_> {
    /// Makes a collection and returns it. The generated [`Collections::create`] takes the same
    /// request as a body.
    pub async fn create_collection(
        &self,
        params: &CreateCollectionParams,
    ) -> Result<Collection, Error> {
        let body = CreateCollectionRequestContent {
            account_id: params.account_id,
            collection: CollectionParams {
                name: params.name.clone(),
                summary: present(params.summary.as_deref()),
            },
        };
        self.create(&body).await
    }

    /// Renames a collection or changes or clears its summary. The generated
    /// [`Collections::update`] takes the same request as a body.
    pub async fn update_collection(
        &self,
        collection_id: i64,
        params: &UpdateCollectionParams,
    ) -> Result<(), Error> {
        let body = UpdateCollectionRequestContent {
            collection: CollectionPayload {
                name: present(params.name.as_deref()),
                summary: params.summary.clone(),
            },
        };
        self.update(collection_id, &body).await
    }

    /// Files a topic into a collection. The generated [`Collections::create_topic_collecting`]
    /// is the same call.
    pub async fn add_topic(&self, topic_id: i64, collection_id: i64) -> Result<(), Error> {
        self.create_topic_collecting(topic_id, collection_id).await
    }

    /// Takes a topic back out of a collection. A shadowed topic is left alone. The generated
    /// [`Collections::delete_topic_collecting`] is the same call.
    pub async fn remove_topic(&self, topic_id: i64, collection_id: i64) -> Result<(), Error> {
        self.delete_topic_collecting(topic_id, collection_id).await
    }
}

/// An empty string is no value, and is left off the wire like a `None` one — the omission
/// is what tells HEY to leave the field as it is. Only a create's summary and an edit's name
/// read `""` this way; an edit's summary sends it, which clears it.
fn present(value: Option<&str>) -> Option<String> {
    value.filter(|value| !value.is_empty()).map(str::to_string)
}
