document.querySelector('#greeting').addEventListener('submit', event => {
  event.preventDefault()
  const name = document.querySelector('#name').value.trim()
  document.querySelector('#output').textContent = name ? `报名成功：${name}` : '请输入姓名'
})
