// marking_actions.js — حذف کامل علامت‌گذاری (کادر روی تصویر + کارت سایدبار + شماره‌ها)
// این فایل باید آخرین اسکریپت بارگذاری شود تا رفتار قدیمی «پاک کردن متن» راoverride کند.
(function () {
    'use strict';

    var toastTimer = null;
    var toastRaf = null;

    // ─────────────── استایل توست (یک‌بار تزریق می‌شود) ───────────────
    function ensureStyle() {
        if (document.getElementById('marking-actions-style')) return;
        var st = document.createElement('style');
        st.id = 'marking-actions-style';
        st.textContent = [
            '@keyframes mkToastIn{from{opacity:0;transform:translate(-50%,14px)}to{opacity:1;transform:translate(-50%,0)}}',
            '#marking-undo-toast{position:fixed;bottom:24px;left:50%;transform:translate(-50%,0);z-index:99999;',
            'display:flex;align-items:center;gap:12px;direction:rtl;padding:11px 16px 13px;border-radius:14px;',
            'background:linear-gradient(135deg,#1b2330 0%,#2a3446 100%);color:#eef3fa;',
            'font-family:Tahoma,"Segoe UI",sans-serif;font-size:.85rem;max-width:92vw;',
            'border:1px solid rgba(220,53,69,.55);box-shadow:0 14px 38px rgba(0,0,0,.42),0 0 0 1px rgba(255,255,255,.04) inset;',
            'animation:mkToastIn .22s cubic-bezier(.2,.9,.3,1) both;overflow:hidden}',
            '#marking-undo-toast .mk-txt{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}',
            '#marking-undo-toast .mk-num{color:#ff8a94;font-weight:bold}',
            '#marking-undo-toast .mk-undo{cursor:pointer;border:none;border-radius:9px;padding:7px 14px;',
            'background:linear-gradient(135deg,#0d6efd,#0a58ca);color:#fff;font-family:inherit;font-size:.8rem;',
            'font-weight:bold;flex:0 0 auto;transition:filter .15s ease,transform .12s ease}',
            '#marking-undo-toast .mk-undo:hover{filter:brightness(1.12)}',
            '#marking-undo-toast .mk-undo:active{transform:scale(.96)}',
            '#marking-undo-toast .mk-close{cursor:pointer;border:none;background:transparent;color:#93a4bb;',
            'font-size:.95rem;padding:2px 4px;flex:0 0 auto;line-height:1}',
            '#marking-undo-toast .mk-close:hover{color:#e6edf7}',
            '#marking-undo-toast .mk-bar{position:absolute;bottom:0;right:0;height:3px;width:100%;',
            'background:linear-gradient(90deg,#dc3545,#fd7e14);transform-origin:right center}'
        ].join('');
        document.head.appendChild(st);
    }

    function hideToast() {
        if (toastTimer) { clearTimeout(toastTimer); toastTimer = null; }
        if (toastRaf) { cancelAnimationFrame(toastRaf); toastRaf = null; }
        var el = document.getElementById('marking-undo-toast');
        if (el) el.remove();
    }

    function showToast(mark, prevLast) {
        ensureStyle();
        hideToast();

        var label = (mark.displayId !== undefined && mark.displayId !== null) ? mark.displayId : mark.id;
        var toast = document.createElement('div');
        toast.id = 'marking-undo-toast';
        toast.setAttribute('role', 'status');

        var txt = document.createElement('span');
        txt.className = 'mk-txt';
        txt.innerHTML = 'علامت‌گذاری <span class="mk-num">[' + String(label).padStart(3, '0') + ']</span> از پروژه حذف شد.';

        var undo = document.createElement('button');
        undo.type = 'button';
        undo.className = 'mk-undo';
        undo.textContent = 'بازگردانی';
        undo.addEventListener('click', function () {
            hideToast();
            restoreMarking(mark, prevLast);
        });

        var close = document.createElement('button');
        close.type = 'button';
        close.className = 'mk-close';
        close.title = 'بستن';
        close.textContent = '✕';
        close.addEventListener('click', hideToast);

        var bar = document.createElement('div');
        bar.className = 'mk-bar';

        toast.appendChild(txt);
        toast.appendChild(undo);
        toast.appendChild(close);
        toast.appendChild(bar);
        document.body.appendChild(toast);

        var started = Date.now();
        var LIFE = 7000;
        function tick() {
            var left = Math.max(0, 1 - (Date.now() - started) / LIFE);
            bar.style.transform = 'scaleX(' + left + ')';
            if (left > 0) toastRaf = requestAnimationFrame(tick);
        }
        toastRaf = requestAnimationFrame(tick);
        toastTimer = setTimeout(hideToast, LIFE);
    }

    // ─────────────── کمکی‌های رندر ───────────────
    function renumber() {
        markings.sort(function (a, b) { return a.id - b.id; });
        markings.forEach(function (m, i) { m.displayId = i + 1; });
    }

    function redrawImageCanvas(imageId) {
        if (imageId === activeImageIndex) return;
        var im = images[imageId];
        if (!im || !im.context) return;
        im.context.clearRect(0, 0, im.canvas.width, im.canvas.height);
        markings.forEach(function (m) {
            if (m.imageId === imageId && typeof drawMarking === 'function') drawMarking(im.context, m);
        });
    }

    function safe(fn) { try { if (typeof fn === 'function') fn(); } catch (e) { console.error(e); } }

    // ─────────────── حذف کامل ───────────────
    function removeMarkingFully(id) {
        if (typeof markings === 'undefined' || !Array.isArray(markings)) return null;
        var index = markings.findIndex(function (m) { return m.id === id; });
        if (index === -1) return null;

        var mark = markings[index];
        var imageId = mark.imageId;
        var pos = ((mark.displayId !== undefined && mark.displayId !== null) ? mark.displayId : (index + 1)) - 1;
        var prevLast = (typeof lastProcessedMarkingIndex === 'number') ? lastProcessedMarkingIndex : -1;

        safe(pushToHistory);

        if (mark.overlayElement) {
            try { mark.overlayElement.remove(); } catch (_) {}
            mark.overlayElement = null;
        }
        markings.splice(index, 1);

        if (typeof lastProcessedMarkingIndex === 'number' && pos <= lastProcessedMarkingIndex) {
            lastProcessedMarkingIndex = Math.max(-1, lastProcessedMarkingIndex - 1);
        }

        if (Array.isArray(currentBatchMarkings)) {
            var bi = currentBatchMarkings.indexOf(mark);
            if (bi > -1) currentBatchMarkings.splice(bi, 1);
            if (isAwaitingConfirmation && currentBatchMarkings.length === 0) {
                isAwaitingConfirmation = false;
                if (typeof autoAdvanceTimerId !== 'undefined' && autoAdvanceTimerId) {
                    clearTimeout(autoAdvanceTimerId);
                    autoAdvanceTimerId = null;
                    isAutoAdvancePending = false;
                    var badge = document.getElementById('confirm-badge');
                    if (badge) badge.textContent = '';
                    if (typeof confirmNextBtn !== 'undefined' && confirmNextBtn) confirmNextBtn.classList.remove('auto-mode-active');
                }
            }
        }

        if (selectedMarking && selectedMarking.id === id) {
            selectedMarking = null;
            safe(function () { highlightSidebarItem(null); });
        }

        renumber();
        safe(redrawAllMarkings);
        redrawImageCanvas(imageId);
        safe(updateOutputList);
        safe(updateButtonStates);
        safe(saveStateToServer);

        showToast(mark, prevLast);
        return mark;
    }

    function restoreMarking(mark, prevLast) {
        if (markings.some(function (m) { return m.id === mark.id; })) return;
        safe(pushToHistory);
        if (!images[mark.imageId] && mark.imageName) {
            var i = images.findIndex(function (im) { return im.name === mark.imageName; });
            if (i !== -1) mark.imageId = i;
        }
        mark.overlayElement = null;
        markings.push(mark);
        if (typeof nextMarkingId === 'number' && mark.id >= nextMarkingId) nextMarkingId = mark.id + 1;
        if (typeof prevLast === 'number') lastProcessedMarkingIndex = prevLast;
        renumber();
        safe(redrawAllMarkings);
        redrawImageCanvas(mark.imageId);
        safe(updateOutputList);
        safe(updateButtonStates);
        safe(saveStateToServer);
    }

    // ─────────────── override رفتار قدیمی ───────────────
    window.removeMarkingFully = removeMarkingFully;
    window.deleteMarking = function (id) { return removeMarkingFully(id); };
    window.deleteSingleOutput = function (id) { return removeMarkingFully(id); };

    // ─────────────── کلیک روی × (delegation، فاز capture) ───────────────
    document.addEventListener('click', function (e) {
        var t = e.target;
        if (!t || !t.closest) return;
        var btn = t.closest('.delete-output-btn');
        if (!btn) return;
        var card = btn.closest('.output-item');
        if (!card) return;
        e.preventDefault();
        e.stopPropagation();
        var id = parseInt(card.dataset.markId, 10);
        if (!isNaN(id)) removeMarkingFully(id);
    }, true);

    // ─────────────── برچسب صحیح روی همهٔ دکمه‌ها ───────────────
    function relabel() {
        var list = document.querySelectorAll('.delete-output-btn');
        for (var i = 0; i < list.length; i++) {
            list[i].title = 'حذف علامت‌گذاری';
            list[i].setAttribute('aria-label', 'حذف علامت‌گذاری');
        }
    }

    function boot() {
        ensureStyle();
        relabel();
        var listEl = document.getElementById('output-list');
        if (listEl && typeof MutationObserver === 'function') {
            new MutationObserver(relabel).observe(listEl, { childList: true, subtree: true });
        }
    }

    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', boot);
    } else {
        boot();
    }
})();