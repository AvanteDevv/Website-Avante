/* =========================================================
   MI PERFIL — datos reales de la cuenta logueada.
     PUT /api/mi-perfil -> guardar nombre(s), apellido(s), correo y teléfono
   (el cambio de contraseña se movió a Configuración)
   ========================================================= */

function setStatus(el, msg, kind){
  if (!el) return;
  el.textContent = msg || '';
  el.className = 'form-status' + (kind ? ' ' + kind : '');
}

/* ---------- Teléfono con lada ----------
   Se guarda igual que antes para México (10 dígitos, sin lada) y con
   la lada al frente para otros países ("+1 6025551234" → "+16025551234"). */
const ladaSel = document.getElementById('pfLada');
const phoneIn = document.getElementById('pfPhone');
if (ladaSel && phoneIn) {
  const saved = (phoneIn.closest('.phone-field').getAttribute('data-phone') || '').replace(/[^\d+]/g, '');
  if (/^\+1\d{10}$/.test(saved)) { ladaSel.value = '+1'; phoneIn.value = saved.slice(2); }
  else if (/^\+52\d{10}$/.test(saved)) { ladaSel.value = '+52'; phoneIn.value = saved.slice(3); }
  else phoneIn.value = saved.replace(/\D/g, '').slice(-10);
  // El mismo dropdown animado del panel (av-select.js) en vez del nativo
  if (window.AvSelect) AvSelect.enhance(ladaSel);
  phoneIn.addEventListener('input', () => {
    const v = phoneIn.value.replace(/\D/g, '').slice(0, 10);
    if (v !== phoneIn.value) phoneIn.value = v;
  });
}
function phoneValue() {
  const d = phoneIn ? phoneIn.value.replace(/\D/g, '') : '';
  if (!d) return '';
  return ladaSel && ladaSel.value !== '+52' ? ladaSel.value + d : d;
}

/* ---------- Datos personales ---------- */
const profileForm = document.getElementById('profileForm');
const profileStatus = document.getElementById('profileStatus');
const profileSubmit = document.getElementById('profileSubmit');

if (profileForm) {
  profileForm.addEventListener('submit', async (e) => {
    e.preventDefault();
    setStatus(profileStatus, '');
    const digits = phoneIn ? phoneIn.value.replace(/\D/g, '') : '';
    if (digits && digits.length !== 10) {
      setStatus(profileStatus, 'El teléfono debe tener 10 dígitos.', 'error');
      phoneIn.focus();
      return;
    }
    profileSubmit.disabled = true;

    const payload = {
      name: document.getElementById('pfName').value.trim(),
      apellido: document.getElementById('pfApellido').value.trim(),
      email: document.getElementById('pfEmail').value.trim(),
      phone: phoneValue()
    };

    try {
      const res = await fetch('/api/mi-perfil', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || 'No se pudieron guardar los cambios.');
      setStatus(profileStatus, data.message || 'Cambios guardados.', 'ok');
    } catch (err) {
      setStatus(profileStatus, err.message || 'No se pudieron guardar los cambios.', 'error');
    } finally {
      profileSubmit.disabled = false;
    }
  });
}

if (window.feather) feather.replace();