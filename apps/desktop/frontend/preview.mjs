// Keep grading keys out of WebView assets. The desktop grader reads its own catalog.db.
import {readFile,writeFile} from 'node:fs/promises'
const path = name => new URL(name,import.meta.url)
const data = JSON.parse(await readFile(path('../../../content/seed/courses.json'),'utf8'))
for(const task of data.tasks) {
  if(task.quiz)task.quiz=task.quiz.map(({type,prompt,snippet,options})=>({type,prompt,snippet,options}))
}
await writeFile(path('dist/preview.json'), JSON.stringify(data))
