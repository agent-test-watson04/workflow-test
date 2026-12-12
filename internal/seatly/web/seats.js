const form = document.getElementById('seat-form');
if (form) {
  const selection = document.getElementById('selection');
  form.addEventListener('change', (event) => {
    const checked = [...form.querySelectorAll('input[name="seats"]:checked')];
    if (checked.length > 6) {
      event.target.checked = false;
      selection.textContent = 'Choose no more than 6 seats.';
      return;
    }
    selection.textContent = checked.length ? `${checked.length} selected: ${checked.map(input => input.value).join(', ')}` : 'Select up to 6 seats';
  });
  form.addEventListener('submit', (event) => {
    if (!form.querySelector('input[name="seats"]:checked')) {
      event.preventDefault();
      selection.textContent = 'Select at least one available seat.';
      return;
    }
    form.querySelector('button[type="submit"]')?.setAttribute('disabled', '');
  });
}
