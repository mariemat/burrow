export namespace main {
	
	export class NewTerminalResult {
	    id: string;
	    wsUrl: string;
	
	    static createFrom(source: any = {}) {
	        return new NewTerminalResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.wsUrl = source["wsUrl"];
	    }
	}

}

