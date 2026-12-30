// Numbers are whole points. No total is returned until all components are known.
export type AssignmentGrade = {
  automatic: number
  functionality?: number
  quality?: number
  standards?: number
  understanding?: number
  total?: number
}
export type AssignmentReview = {
  decision: 'passed' | 'changes_requested'
  feedback: string
  scores: {
    functionality?: number  // 0–60, only when functionality requires human review
    quality: number        // 0–20
    standards: number      // 0–10
    understanding: number  // 0–10
  }
}
