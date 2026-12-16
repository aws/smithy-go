# v1.2.3 (2026-12-16)

* **Dependency Update**: Bump minimum Go version to 1.25.

# v1.2.2 (2026-11-09)

* **Bug Fix**: Sort canonical query parameters after URI-encoding them, as required by SigV4.

# v1.2.1 (2026-07-16)

* **Bug Fix**: Use r.URL.Host when r.Host is unset.

# v1.2.0 (2026-06-02)

* **Feature**: Add event stream signer.

# v1.1.3 (2026-04-02)

* **Bug Fix**: Add additional sigv4 configuration.

# v1.1.2 (2026-02-27)

* **Dependency Update**: Bump minimum go version to 1.24.

# v1.1.1 (2025-10-15)

* **Dependency Update**: Bump minimum go version to 1.23.

# v1.1.0 (2025-09-18)

* **Feature**: Added support for SIG4/SIGV4A querystring authentication.

# v1.0.0 (2024-09-25)

* **Release**: Initial release of module aws-http-auth, which implements generically consumable SigV4 and SigV4a request signing.

