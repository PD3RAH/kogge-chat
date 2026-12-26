import { test } from '@e2e-dev/web';
import { expect } from 'e2e';

test('home page renders and asks for the first-run setup', async ({ app, browser }) => {
  await app.open('/');
  await expect(browser.locator('header h1')).toBeVisible();
  await expect(browser.locator('header h1')).toHaveText('KOGGE Chat');
  // Opened by app.js only after /api/config answers with an empty profile, so
  // this covers the backend and proves the user's own settings are not in use.
  await expect(browser.locator('#wzCall')).toBeVisible();
});

// With the model key in the environment, uncomment:
// test('the agent switches the language', async ({ app, agent }) => {
//   await app.open('/');
//   await agent.act('set the interface language to English');
//   await agent.assert('is the interface shown in English?');
// });
