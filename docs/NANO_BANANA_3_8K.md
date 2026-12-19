# Nano Banana 3 / 8K image-tier iteration

## Scope
This branch merges official upstream/main fd2cd2e02 (2026-12-19) into the local customized baseline, preserving the existing custom features. Adds independent `image_price_8k` in group create/update/clear/duplicate/cache/DTO/repository and a nullable database migration. Original workspace is not replaced; no live deployment or paid image request is performed.

## Behavior
- Explicit `8K` and actual output dimensions above the 4K pixel-area ceiling retain their 8K billing tier; official wide 4K images stay 4K.
- OpenAI-compatible account size capabilities require explicit 8K opt-in. Existing absent/empty/legacy-three settings do not gain 8K. Four explicitly selected tiers persist as an explicit capability list.
- Exact `gemini-nano-banana-3` is recognized as image generation and included in Gemini model choices. Old aliases and existing account mappings are unchanged. Antigravity availability is NOT implied.
- Vertex requests for this model use `global`, including accounts configured to a specific region; regional cachedContent is rejected instead of sent to a known unsupported endpoint.
- Price8K takes priority independently; zero explicitly means free, negative update sentinel clears, omitted leaves unchanged. Auth snapshot version29 forces pre-8K cached group pricing to reload.
- Default image-output-only standard price is $0.3402 for 8K; exact Nano Banana3 uses identified dynamic image-output-token pricing when available, otherwise 11,340 x $30/1M. Unknown model 8K uses this dedicated fallback as a local pricing policy, NOT a provider quote. Configure an explicit group/channel price for your upstream costs, tier, markup, and discounts. Input/text/thinking fees and priority/batch prices are separate. Existing legacy defaults are unchanged.
- The group pricing page is a billing configuration, not an instruction that forces returned images to 8K. No 4K image is relabeled or locally upscaled.

## Deployment prerequisites
1. Back up the production database and deploy this branch with migration254 (nullable additive column, idempotent). No schema-down destructive migration is provided; retaining a nullable extra column is safe for old code rollback.
2. Verify the actual group account model mapping points to `gemini-nano-banana-3`, and the provider/protocol truly supports it. Native Gemini `generateContent` uses `generationConfig.imageConfig.imageSize: "8K"`; OpenAI-compatible accounts must use a provider implementing its image endpoint. This patch does not invent an OpenAI-to-Gemini protocol bridge or a new Interactions API endpoint.
3. Set independent 8K retail price. On OpenAI-compatible account settings, explicitly enable8K only for proven-capable accounts.
4. First paid acceptance should request one image, verify actual decoded dimensions (1:1 8192x8192 or corresponding aspect ratio), recorded input/output/billing tier8K, and final deduction. Repeat older three tiers as regressions.
5. Keep client/proxy timeouts at least300s where required by provider. Evaluate response memory, gateway.upstream_response_read_max_bytes (default128MiB), max_line_size for SSE, image storage download limit(default32MiB), concurrency and retained history using measured8K payloads. Limits were NOT blindly raised globally. A large inline PNG may exceed current defaults; use suitable JPEG/stream/direct object delivery where supported. End-to-end8K is not claimed before this provider/payload check.

## Verification
See external VERIFICATION.txt, FRONTEND_RESULT.md, BACKEND_RESULT.md and REVIEW.md for commands, literal outputs, errors/corrections and scoped database results. Frontend typecheck and production bundling were run separately to avoid duplicate checker memory pressure. No claims of a live provider request or full repository test suite are made.

## Sources checked 2026-12-19
- https://docs.cloud.google.com/gemini/platform/models/gemini/nano-banana-3
- https://docs.cloud.google.com/gemini/platform/models/guides/gemini-nano-banana-3
- https://cloud.google.com/model-garden/pricing
