# E-WEB-014: sitemap too large

The `Sitemap` method of the root page's data provider listed more than 50,000 pages, or pages whose
sitemap passes 52,428,800 bytes of XML, the most that search engines read from one sitemap. The
framework stops writing at that bound, logs this error and answers `/sitemap.xml` with 500, with no
part of the sitemap.

See [A sitemap of public pages](../tasks/sitemap.md).

**Fix:** list at most 50,000 pages, and fewer when they have many alternates or images: leave out
the pages that matter least.
