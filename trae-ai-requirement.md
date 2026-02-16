Please create a project named external-dns-volcdns-webhook that provides the following features:
- It implements the external-dns webhook provider; see https://kubernetes-sigs.github.io/external-dns/v0.15.0/docs/tutorials/webhook-provider/ for more details.
- Within the interfaces defined by the external-dns webhook, it calls Volcengine DNS APIs to perform various operations on DNS records. The Volcengine DNS API implementation is at https://github.com/volcengine/volcengine-go-sdk/tree/master/service/dns.
- There is an existing project https://github.com/volcengine/external-dns-volcengine-webhook for private zones that can be used as a reference, but external-dns-volcdns-webhook should only target public zones. Reuse as much of that project's code as possible, only replacing the private-zone logic with public-zone logic, as long as it remains functional.
- Keep the authentication approach consistent with external-dns-volcengine-webhook and support both AK/SK and IRSA.
- Remove all test code and Helm chart code.
- If the conversation context length exceeds the limit, automatically compact it to reduce the context length.
