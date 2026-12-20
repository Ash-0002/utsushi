// Runs once as the container starts. Waits for the storefront to listen, then
// asks it to drop the pages that were baked at build time, when there was no
// API to read from. Never fails the container: the worst case is a shop that
// shows its placeholder until the normal five-minute refresh.
const secret = process.env.FRONTEND_REVALIDATE_SECRET ?? '';
if (secret.length < 16) {
  console.log('warmup: FRONTEND_REVALIDATE_SECRET is not set, skipping');
  process.exit(0);
}

for (let attempt = 0; attempt < 90; attempt++) {
  try {
    const res = await fetch('http://127.0.0.1:3000/api/revalidate', {
      method: 'POST',
      headers: { 'x-revalidate-secret': secret },
      signal: AbortSignal.timeout(5000),
    });
    console.log(res.ok ? 'warmup: storefront cache cleared' : `warmup: unexpected status ${res.status}`);
    process.exit(0);
  } catch {
    await new Promise((resolve) => setTimeout(resolve, 1000));
  }
}
console.log('warmup: the storefront never came up');
