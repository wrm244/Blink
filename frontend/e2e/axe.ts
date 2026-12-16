import AxeBuilder from '@axe-core/playwright'
import { expect, type Page } from '@playwright/test'

/** 运行 WCAG A/AA 规则并给出可读的失败输出。 */
export async function expectAccessible(page: Page, include?: string): Promise<void> {
  let builder = new AxeBuilder({ page }).withTags([
    'wcag2a',
    'wcag2aa',
    'wcag21a',
    'wcag21aa',
    'wcag22aa',
  ])
  if (include) builder = builder.include(include)
  const results = await builder.analyze()
  const summary = results.violations.map((v) => ({
    id: v.id,
    impact: v.impact,
    help: v.help,
    nodes: v.nodes.map((n) => ({ target: n.target, summary: n.failureSummary })),
  }))
  expect(summary, JSON.stringify(summary, null, 2)).toEqual([])
}
