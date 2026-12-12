// upload_bridge.js — اتصال دکمه‌های آپلود در حالت مرورگر (WebView2 حذف شده)
(function () {
    function bindUpload(btnId, inputId) {
        const btn = document.getElementById(btnId);
        const input = document.getElementById(inputId);
        if (!btn || !input) return;
        btn.addEventListener('click', (e) => {
            e.preventDefault();
            input.click();
        });
        input.addEventListener('change', async (e) => {
            const files = e.target.files;
            if (files && files.length && typeof handleUploadFlow === 'function') {
                await handleUploadFlow(files);
            }
            e.target.value = ''; // اجازه انتخاب مجدد همان فایل
        });
    }

    document.addEventListener('DOMContentLoaded', () => {
        bindUpload('btn-images-chapter', 'image-upload');
        bindUpload('btn-folder-chapter', 'folder-upload');
        bindUpload('btn-zip-chapter', 'zip-upload');

        // بازخوانی گره‌های سایدبار بعد از settles شدن layout
        try {
            if (typeof outputList !== 'undefined') outputList = document.getElementById('output-list');
            if (typeof rightSidebar !== 'undefined') rightSidebar = document.getElementById('right-sidebar');
        } catch (_) {}
        setTimeout(() => {
            if (typeof updateOutputList === 'function') updateOutputList();
            if (typeof redrawAllMarkings === 'function') redrawAllMarkings();
        }, 100);
    });
})();