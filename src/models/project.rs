use laravel::model::{Faker, IntoCreate, create, factory, model};
use laravel::time::Timestamp;

use crate::support::otlp::Attributes;

#[model]
pub struct Project {
    pub id: u64,
    pub identifier: String,
    pub name: String,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

impl Project {
    /// The project named by `project.name`, or else by the session's git remote.
    pub async fn reporting(attributes: &Attributes) -> laravel::Result<Self> {
        let label = attributes.text("project.name");
        let remote = attributes.text("vcs.repository.url.full");

        let name = label
            .clone()
            .or_else(|| attributes.text("vcs.repository.name"))
            .or_else(|| remote.clone())
            .unwrap_or_else(|| "Unlabelled".to_owned());

        let identifier = label.or(remote).unwrap_or_else(|| "unlabelled".to_owned());

        Project::first_or_create(Project::identifier.eq(identifier), create!(Project { name, .. })).await
    }
}

#[factory(Project)]
pub struct ProjectFactory;

impl ProjectFactory {
    fn definition(fake: &mut Faker) -> impl IntoCreate<Project> {
        let name = fake.unique().word();

        create!(Project {
            identifier: name.clone(),
            name,
        })
    }
}
