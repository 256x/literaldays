# Posting by email with Cloudflare

Write a mail, and a few minutes later it is on the site. Nothing runs on a
server of yours: Cloudflare turns the mail into a Markdown file in the site's
GitHub repository, and the host rebuilds the site as it does for any push.

```
mail  ->  Email Routing  ->  Email Worker  ->  GitHub API (new file)  ->  site rebuilds
```

It suits short posts typed on a phone. The example writes to `content/hoge/`
(see "Short posts" in the [users guide](USERS_GUIDE.md)), but `DIR` and `TAGS` below can point it at
`content/posts/` instead.

## Set up

You need a domain on Cloudflare, and a site that is built from a GitHub
repository (Cloudflare Pages, for instance).

1. **Token.** On GitHub, create a fine-grained personal access token that has
   only this repository, with *Contents: Read and write*.
2. **Worker.** In the Cloudflare dashboard, Workers & Pages, create a Worker and
   paste [`email-worker.js`](email-worker.js).
3. **Variables.** In the Worker's settings add:

   | name | value |
   |---|---|
   | `GITHUB_TOKEN` | the token, as a *secret* |
   | `REPO` | `you/yoursite` |
   | `ALLOW` | your own address, comma separated for several |
   | `DIR`, `TAGS`, `BRANCH` | optional; see the top of the file |
   | `OFFSET_HOURS` | optional, hours east of UTC for the date, `9` for Japan |

4. **Address.** Email, Email Routing, enable it for the domain, add a custom
   address such as `post@example.com` and set its action to *Send to a Worker*
   with the Worker above. Cloudflare adds the DNS records that mail needs when
   you turn Email Routing on.

Send a mail to the address from one of the `ALLOW` addresses. The body (the
`text/plain` part) becomes the post. The Worker's *Logs* tab shows any error.

## Things to know

- **The From address can be forged.** `ALLOW` keeps out ordinary strangers, not
  someone who knows your allowed address and spoofs it. Treat the address of
  the route as a secret too: `post-7k3q9x@example.com` is better than
  `post@example.com`.
- Every mail is one commit, so the site rebuilds once per post.
- Send plain text. Only the `text/plain` part is used, and attachments are
  dropped. A mail that has no plain text part is posted as its raw source.
- The token can write to the repository. Keep it scoped to that one repository,
  and keep it a secret, never a plain variable.
- A wrong setting shows up as an error in the Worker's logs. Check there first,
  and do not count on a failed post being retried.
