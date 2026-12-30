document.querySelector('#greeting').addEventListener('submit', event => {
  event.preventDefault()
  document.querySelector('#output').textContent = '请输入姓名'
})
