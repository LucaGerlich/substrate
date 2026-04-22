import { Routes, Route } from 'react-router-dom'
import { Editor } from './Editor'

export function App() {
  return (
    <Routes>
      <Route path="/new" element={<Editor />} />
      <Route path="/*" element={<Editor />} />
    </Routes>
  )
}
