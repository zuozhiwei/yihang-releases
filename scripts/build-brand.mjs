// Regenerate web and native icons from the homepage vector.
import { chromium } from '../packages/test-runner/node_modules/playwright/index.mjs'
import { readFileSync, writeFileSync } from 'node:fs'
const svg = readFileSync('apps/server/home/brand.svg','utf8')
for (const dest of ['apps/desktop/frontend/src/assets/brand.svg','apps/admin/src/brand.svg']) {
  writeFileSync(dest,svg)
}
const browser = await chromium.launch()
try {
  const page = await browser.newPage({viewport:{width:1024,height:1024}})
  await page.setContent('<style>body{margin:0}svg{display:block}</style>'+svg)
  await page.screenshot({path:'deploy/brand.png',omitBackground:true})
  await page.addStyleTag({content:'body{box-sizing:border-box;width:824px;height:824px;margin:100px;filter:drop-shadow(0 13px 14px #23104138)}'})
  await page.screenshot({path:'deploy/brand-mac.png',omitBackground:true})
} finally {
  await browser.close()
}
