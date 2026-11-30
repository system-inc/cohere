// Print a recipe book chapter by chapter. A for-of over chapters prints a heading, awaits that
// chapter's recipes, prints them, and prints a blank line. What the reader sees is the order, so the
// loop is sequential on purpose. The inner for-of that prints each recipe holds no await.
interface RecipeInterface {
    name: string;
}
interface RecipeBookResponseInterface {
    data?: Array<{ id: string; name: string }>;
}
declare const console: { log(...values: unknown[]): void };

export class RecipeBook {
    static async request(path: string): Promise<RecipeBookResponseInterface | null> {
        return { data: [{ id: path, name: path }] };
    }
    static sortRecipes(recipes: RecipeInterface[]): RecipeInterface[] {
        return recipes;
    }
    static formatRecipeLine(recipe: RecipeInterface, indent = ''): string {
        return indent + recipe.name;
    }

    static async listRecipes(bookId: string, showRetired: boolean = false): Promise<void> {
        const fields = 'name,servings,prepared_at,updated_at,season,author.name';

        const chapters = await this.request(`/books/${bookId}/chapters?fields=name`);

        if(chapters?.data?.length) {
            console.log('Recipes\n');
            for(const chapter of chapters.data) {
                console.log(`── ${chapter.name} ──`);
                const retiredFilter = showRetired ? '' : '&retired=false';
                const chapterRecipes = await this.request(
                    `/chapters/${chapter.id}/recipes?fields=${fields}&limit=100${retiredFilter}`,
                );
                if(chapterRecipes?.data?.length) {
                    for(const recipe of this.sortRecipes(chapterRecipes.data as unknown as RecipeInterface[])) {
                        console.log(this.formatRecipeLine(recipe, '  '));
                    }
                }
                console.log('');
            }
        }
    }
}
