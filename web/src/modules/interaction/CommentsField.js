// TDesign 把透传属性放在包装层，读屏标签和错误说明需要绑定到实际输入控件。
function updateField(wrapper, { value: { label, errorId } }) {
  const input = wrapper.querySelector('input:not([type="hidden"]), textarea')
  if (!input) return
  if (label) input.setAttribute('aria-label', label)
  if (errorId) input.setAttribute('aria-describedby', errorId)
  else input.removeAttribute('aria-describedby')
}

export const vField = { mounted: updateField, updated: updateField }
