import type { MicroQuestion } from '../../../packages/contracts/micro'
import { area, escape as esc, input, select, split } from './editor'
import './micro-editor.css'

const samples: MicroQuestion[] = [
  {
    type: 'choice', prompt: '执行完这两行 JavaScript 后，x 的值是多少？',
    snippet: 'let x = 2;\nx += 3;', options: ['3', '5', '23'], answers: ['5'],
    hint: '把第二行改写为 x = x + 3，再代入第一行的初始值。',
    explanation: 'x 和 3 都是数字。2 加 3 得到 5，结果重新赋给 x。',
  },
  {
    type: 'fill', prompt: '把下划线替换成哪个属性名，可以得到数组中的元素个数？',
    snippet: 'const books = ["风", "雨"];\nconsole.log(books.____);', answers: ['length'],
    hint: '数组有一个表示长度的属性，以小写字母 l 开头。',
    explanation: 'books.length 返回数组长度，这里是 2。读取属性时不用加括号。',
  },
]

const types = { choice: '单选', fill: '填空 / 改错' }
const button = (key: string, title: string, style = '') =>
  `<button type="button" class="button small ${style}" data-micro-action="${key}">${title}</button>`
let radioGroup = 0

function option(group: string, value = '', correct = false) {
  return `<div class="micro-option">
    <label><input type="radio" name="${group}" data-micro-correct ${correct ? 'checked' : ''}><span>正确</span></label>
    <input type="text" name="quizOption" value="${esc(value)}" maxlength="200" placeholder="选项内容">
    ${button('remove-option', '移除', 'subtle')}
  </div>`
}

function card(q?: MicroQuestion) {
  // Keep the radio group independent of array position when cards move.
  const group = 'quizCorrect' + ++radioGroup
  return `<article data-micro-card>
    <div class="micro-row">
      <strong data-card-number></strong>
      <div class="micro-actions">${button('up', '上移')}${button('down', '下移')}${button('remove', '删题', 'subtle')}</div>
    </div>
    ${select('quizType', '题型', q?.type, types)}
    ${area('quizPrompt', '题目', q?.prompt, 2, 'maxlength="300" placeholder="写清楚要判断、补全或改正的内容"')}
    ${area('quizSnippet', '代码或示例（可选）', q?.snippet, 3, 'maxlength="1000" spellcheck="false" placeholder="可用 ____ 标出要补全的位置"')}
    <fieldset data-quiz-choice data-radio-group="${group}">
      <legend>选项与正确答案</legend>
      <p class="muted">添加 2 至 5 个选项，勾选唯一的正确答案。</p>
      <div data-quiz-options>${(q?.options ?? ['', '']).map(v => option(group, v, v === q?.answers?.[0])).join('')}</div>
      ${button('add-option', '＋ 添加选项')}
    </fieldset>
    <fieldset data-quiz-fill>
      <legend>可接受的答案</legend>
      ${area('quizAnswer', '每行一个，最多 6 个', q?.type === 'fill' ? q.answers?.join('\n') : '', 2, 'spellcheck="false" placeholder="例如 length"')}
      <p class="muted">每个答案最多 200 字。忽略首尾空白，区分大小写，中间的空格和标点须完全一致。</p>
    </fieldset>
    ${area('quizHint', '答错后的提示', q?.hint, 2, 'maxlength="300" placeholder="给下一步思路，留出重试机会"')}
    ${area('quizExplanation', '答对后的解析', q?.explanation, 2, 'maxlength="500" placeholder="说明答案为什么正确"')}
    <p class="micro-error" role="alert"></p>
  </article>`
}

export function microEditor(quiz?: MicroQuestion[]) {
  return `<fieldset data-micro-editor disabled hidden>
    <legend>即时练习</legend>
    <p class="muted">每关 1 至 6 题。学生可直接答题，答错后查看提示重试，全部答对后首次获得本关 XP。</p>
    <div class="micro-actions">${button('example', '填入两道示例')}${button('preview', '预览答题')}${button('undo', '撤销删题')}</div>
    <p data-micro-status role="status"></p>
    <section data-micro-preview tabindex="-1" hidden></section>
    <div data-micro-list>${quiz?.length ? quiz.map(card).join('') : card()}</div>
    <div class="micro-row">
      <div class="micro-actions">${button('add', '＋ 添加题卡')}${button('preview', '从头试答')}</div>
      <small data-micro-count></small>
    </div>
  </fieldset>`
}

const findButton = (root: Element, key: string) => root.querySelector<HTMLButtonElement>('[data-micro-action="' + key + '"]')!
const cards = (root: Element) => [...root.querySelectorAll<HTMLElement>('[data-micro-card]')]
const field = (root: Element, name: string) => root.querySelector<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>('[name=' + name + ']')!
const status = (root: Element, message = '') => { root.querySelector('[data-micro-status]')!.textContent = message }
const deleted = new WeakMap<HTMLElement, { node: HTMLElement; index: number }>()
const behavior = (root: Element) => root.querySelector<HTMLElement>('[data-micro-preview]')!

function dismiss(root: Element) {
  const box = behavior(root)
  box.hidden = true
  box.replaceChildren()
}

function blank(item: HTMLElement) {
  return ![...item.querySelectorAll<HTMLInputElement | HTMLTextAreaElement>('input[type=text], textarea')].some(el => el.value)
    && !item.querySelector('[data-micro-correct]:checked')
}

export function syncMicro(root: HTMLElement) {
  const items = cards(root)
  findButton(root, 'example').disabled = items.length !== 1 || !blank(items[0])
  findButton(root, 'undo').hidden = !deleted.has(root) || items.length >= 6
  findButton(root, 'add').disabled = items.length >= 6
  root.querySelector('[data-micro-count]')!.textContent = items.length + ' / 6 题'
  items.forEach((item, i) => {
    item.querySelector('[data-card-number]')!.textContent = '第 ' + (i + 1) + ' 题'
    findButton(item, 'up').disabled = i === 0
    findButton(item, 'down').disabled = i === items.length - 1
    findButton(item, 'remove').disabled = items.length === 1
    const choice = field(item, 'quizType').value === 'choice'
    const choices = item.querySelector<HTMLFieldSetElement>('[data-quiz-choice]')!
    const fill = item.querySelector<HTMLFieldSetElement>('[data-quiz-fill]')!
    choices.hidden = choices.disabled = !choice
    fill.hidden = fill.disabled = choice
    const rows = item.querySelectorAll('.micro-option')
    findButton(item, 'add-option').disabled = rows.length >= 5
    rows.forEach((row, j) => {
      const letter = String.fromCharCode(65 + j)
      field(row, 'quizOption').setAttribute('aria-label', '选项 ' + letter)
      row.querySelector('[data-micro-correct]')!.setAttribute('aria-label', '选择 ' + letter + ' 为正确答案')
      findButton(row, 'remove-option').disabled = rows.length <= 2
    })
  })
}

export function microInput(target: HTMLElement) {
  const root = target.closest<HTMLElement>('[data-micro-editor]')
  if (!root || target.closest('[data-micro-preview]')) return
  dismiss(root)
  status(root)
  const item = target.closest('[data-micro-card]')
  if (item) item.querySelector('.micro-error')!.textContent = ''
  const items = cards(root)
  findButton(root, 'example').disabled = items.length !== 1 || !blank(items[0])
  if (target.matches('[name=quizType]')) syncMicro(root)
}

export function readMicro(root: Element): MicroQuestion[] {
  const items = cards(root)
  if (!items.length || items.length > 6) throw new Error('即时练习须有 1 至 6 题。')
  return items.map((item, i) => {
    const invalid = (input: HTMLElement, text: string): never => {
      const message = '第 ' + (i + 1) + ' 题' + text
      item.querySelector('.micro-error')!.textContent = message
      status(root, message)
      input.focus()
      throw new Error(message)
    }
    const text = (name: string, limit: number, label: string) => {
      const input = field(item, name)
      const value = input.value.trim()
      if (!value || Array.from(value).length > limit) invalid(input, '请填写' + label + '，最多 ' + limit + ' 字。')
      return value
    }
    const type = field(item, 'quizType').value as MicroQuestion['type']
    const prompt = text('quizPrompt', 300, '题目')
    const snippet = field(item, 'quizSnippet').value
    let options: string[] | undefined
    let answers: string[]
    if (type === 'choice') {
      const inputs = [...item.querySelectorAll<HTMLInputElement>('[name=quizOption]')]
      options = inputs.map(el => el.value.trim())
      for (const [j, value] of options.entries()) {
        if (!value) invalid(inputs[j], '的选项不能为空。')
        if (options.indexOf(value) !== j) invalid(inputs[j], '有重复选项，请更换内容。')
      }
      const radios = [...item.querySelectorAll<HTMLInputElement>('[data-micro-correct]')]
      const selected = radios.findIndex(r => r.checked)
      if (selected < 0) invalid(radios[0], '请选择一个正确答案。')
      answers = [options[selected]]
    } else {
      const input = field(item, 'quizAnswer')
      answers = split(input.value)
      if (!answers.length || answers.length > 6 || answers.some(a => Array.from(a).length > 200)) {
        invalid(input, '请填写 1 至 6 个答案，每行一个，最多 200 字。')
      }
      if (new Set(answers).size !== answers.length) invalid(input, '有重复答案，同一答案只需填写一次。')
    }
    return { type, prompt, snippet: snippet.trim() ? snippet : undefined, options, answers,
      hint: text('quizHint', 300, '答错提示'), explanation: text('quizExplanation', 500, '答对解析') }
  })
}

function preview(root: HTMLElement, quiz: MicroQuestion[], index = 0) {
  const box = behavior(root)
  box.hidden = false
  box.dataset.index = String(index)
  const item = quiz[index]
  box.innerHTML = `<div class="micro-row"><strong>本地试答 · 第 ${index + 1} / ${quiz.length} 题</strong>${button('close', '关闭预览')}</div>
    <p class="muted">仅供教师核对题卡，不计进度和 XP。</p>
    <h3 class="multiline">${esc(item.prompt)}</h3>
    ${item.snippet ? `<pre><code>${esc(item.snippet)}</code></pre>` : ''}
    ${item.type === 'choice' ? item.options!.map(value =>
      `<label class="micro-pick"><input type="radio" name="previewAnswer" value="${esc(value)}"><span>${esc(value)}</span></label>`
    ).join('') : input('previewAnswer', '试填答案', '', 'autocomplete="off" spellcheck="false" maxlength="200"')}
    <p data-preview-feedback role="status"></p>
    <div class="micro-actions">${button('check', '检查答案', 'primary')}</div>`
  box.focus({ preventScroll: true })
  box.scrollIntoView({ block: 'nearest' })
}

function check(root: HTMLElement, quiz: MicroQuestion[]) {
  const box = behavior(root)
  const index = Number(box.dataset.index)
  const item = quiz[index]
  const feedback = box.querySelector<HTMLElement>('[data-preview-feedback]')!
  const answer = box.querySelector<HTMLInputElement>('[name=previewAnswer]:checked, input[name=previewAnswer]:not([type])')?.value.trim()
  const correct = Boolean(answer && item.answers!.includes(answer))
  feedback.className = correct ? 'micro-pass' : 'micro-retry'
  feedback.textContent = !answer ? '请先选择或填写答案。' : correct ? '答对了！' + item.explanation : '再试一次。' + item.hint
  if (!correct) return
  for (const el of box.querySelectorAll<HTMLInputElement>('input')) el.disabled = true
  const last = index + 1 === quiz.length
  if (last) feedback.textContent += '　全部题卡已通过。'
  findButton(box, 'check').outerHTML = last ? button('restart', '再练一次') : button('next', '下一题', 'primary')
  findButton(box, last ? 'restart' : 'next').focus()
}

export function handleMicroAction(event: Event) {
  if (!(event.target instanceof Element)) return false
  const trigger = event.target.closest<HTMLButtonElement>('[data-micro-action]')
  const root = trigger?.closest<HTMLElement>('[data-micro-editor]')
  if (!trigger || !root) return false
  const list = root.querySelector<HTMLElement>('[data-micro-list]')!
  const item = trigger.closest<HTMLElement>('[data-micro-card]')!
  const items = cards(root)
  const key = trigger.dataset.microAction
  let focus: HTMLElement | null = null
  status(root)
  if (key === 'preview' || key === 'restart' || key === 'next' || key === 'check') {
    try {
      const quiz = readMicro(root)
      if (key === 'check') check(root, quiz)
      else preview(root, quiz, key === 'next' ? Number(behavior(root).dataset.index) + 1 : 0)
    } catch (error) {
      status(root, error instanceof Error ? error.message : '请先检查题卡内容。')
    }
    return true
  }
  dismiss(root)
  switch (key) {
    case 'close': focus = findButton(root, 'preview'); break
    case 'example': {
      if (items.length !== 1 || !blank(items[0])) return true
      list.innerHTML = samples.map(card).join('')
      const form = trigger.form!
      if (!field(form, 'title').value) field(form, 'title').value = '变量与数组'
      if (!field(form, 'summary').value) field(form, 'summary').value = '判断变量的变化，再补全读取数组长度的代码。'
      status(root, '已填入两道可修改的 JavaScript 示例。试答后请核对记录 ID、名称和 XP。')
      break
    }
    case 'add':
      if (items.length >= 6) return true
      list.insertAdjacentHTML('beforeend', card())
      focus = field(list.lastElementChild!, 'quizPrompt')
      break
    case 'remove':
      if (items.length <= 1) return true
      deleted.set(root, { node: item, index: items.indexOf(item) })
      item.remove()
      status(root, '已删除题卡，可撤销最近一次删题。')
      focus = findButton(root, 'undo')
      break
    case 'undo': {
      const last = deleted.get(root)
      if (last && items.length < 6) {
        list.insertBefore(last.node, items[last.index] ?? null)
        focus = field(last.node, 'quizPrompt')
        deleted.delete(root)
      }
      break
    }
    case 'up':
      if (item.previousElementSibling) list.insertBefore(item, item.previousElementSibling)
      focus = field(item, 'quizPrompt')
      break
    case 'down':
      if (item.nextElementSibling) list.insertBefore(item.nextElementSibling, item)
      focus = field(item, 'quizPrompt')
      break
    case 'add-option': {
      const group = item.querySelector<HTMLElement>('[data-quiz-choice]')!
      const rows = group.querySelector('[data-quiz-options]')!
      if (rows.childElementCount < 5) {
        rows.insertAdjacentHTML('beforeend', option(group.dataset.radioGroup!))
        focus = field(rows.lastElementChild!, 'quizOption')
      }
      break
    }
    case 'remove-option': {
      const row = trigger.closest('.micro-option')!
      if (row.parentElement!.childElementCount > 2) row.remove()
      focus = findButton(item, 'add-option')
      break
    }
  }
  syncMicro(root)
  focus?.focus()
  return true
}
