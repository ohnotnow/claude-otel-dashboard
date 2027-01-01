use laravel::http::{Next, Request, Response, middleware};

/// Stops another website pointing its own domain at this machine to read captured sessions.
///
/// Laravel's own host check is off in the local environment, the only one this app runs in.
#[middleware]
pub async fn refuse_unknown_hosts(request: Request, next: Next) -> laravel::Result<Response> {
    if request.header("host").is_some_and(|host| !is_ours(host)) {
        laravel::abort!(403);
    }

    Ok(next.run(request).await)
}

fn is_ours(host: &str) -> bool {
    let name = host
        .rsplit_once(':')
        .map_or(host, |(name, _)| name)
        .to_ascii_lowercase();

    matches!(name.as_str(), "localhost" | "127.0.0.1" | "[::1]")
        || name.ends_with(".localhost")
        || name.ends_with(".ts.net")
}
