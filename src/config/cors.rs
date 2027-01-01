use laravel::config;
use laravel::config::cors::{Allowed, Cors};
use laravel::time::ToSpan;

// No paths: captured sessions hold secrets, so no other website may read from or post to this app...
#[config::section]
fn cors() -> Cors {
    Cors {
        paths: Vec::new(),
        methods: Allowed::Any,
        origins: Allowed::Any,
        origin_patterns: Vec::new(),
        headers: Allowed::Any,
        exposed_headers: Vec::new(),
        max_age: Some(0.seconds().into()),
        credentials: false,
    }
}
