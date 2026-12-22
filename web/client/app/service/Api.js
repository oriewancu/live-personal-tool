Ext.define('LivePersonalTool.service.Api', {
  singleton: true,

  request: function (options) {
    Ext.Ajax.request({
      url: options.url.indexOf('/api/') === 0 ? options.url : '/api/v1' + options.url,
      method: options.method || 'GET',
      jsonData: options.data,
      rawData: options.rawData,
      headers: Ext.apply({ 'X-Client-ID': this.getClientID() }, options.headers || {}),
      success: function (response) {
        var value = null;
        if (response.responseText) {
          try {
            value = Ext.decode(response.responseText);
          } catch (error) {
            Ext.Msg.alert('Response error', 'The server returned invalid JSON.');
            return;
          }
        }
        if (options.success) {
          options.success(value, response);
        }
      },
      failure: function (response) {
        var payload;
        try {
          payload = Ext.decode(response.responseText || '{}');
        } catch (error) {
          payload = {};
        }
        var message = payload.error || response.statusText || 'Request failed.';
        if (options.failure) {
          options.failure(message, response);
        } else {
          Ext.Msg.alert('Request failed', Ext.String.htmlEncode(message));
        }
      }
    });
  },

  store: function (url, fields, extra) {
    return Ext.create('Ext.data.Store', Ext.apply({
      fields: fields,
      autoLoad: true,
      proxy: {
        type: 'ajax',
        url: '/api/v1' + url,
        headers: { 'X-Client-ID': this.getClientID() },
        reader: {
          type: 'json',
          rootProperty: 'data',
          totalProperty: 'total',
          transform: function (data) {
            return Ext.isArray(data) ? { data: data, total: data.length } : data;
          }
        },
        listeners: {
          exception: function (proxy, response) {
            var message = 'Could not load data.';
            try {
              message = Ext.decode(response.responseText).error || message;
            } catch (error) {
              // Keep the generic message for non-JSON network failures.
            }
            Ext.Msg.alert('Load failed', Ext.String.htmlEncode(message));
          }
        }
      }
    }, extra || {}));
  },

  getClientID: function () {
    var key = 'lpt.clientId';
    var value = window.localStorage.getItem(key);
    if (!value) {
      value = 'web_' + Ext.id(null, '').replace(/[^a-zA-Z0-9_-]/g, '_');
      window.localStorage.setItem(key, value);
    }
    return value;
  },

  today: function () {
    return Ext.Date.format(new Date(), 'Y-m-d');
  },

  idr: function (value) {
    return 'Rp ' + Ext.util.Format.number(value || 0, '0,000');
  },

  toast: function (message) {
    Ext.toast({ html: Ext.String.htmlEncode(message), align: 't', slideInDuration: 150 });
  },

  saveJSON: function (url, data, success, method) {
    var me = this;
    this.request({
      url: url,
      method: method || 'POST',
      data: data,
      success: function (response) {
        me.toast('Saved successfully.');
        if (success) {
          success(response);
        }
      }
    });
  }
});
